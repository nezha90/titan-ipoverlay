package logic

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"titan-ipoverlay/ippop/rpc/serverapi"
	"titan-ipoverlay/manager/internal/svc"
	"titan-ipoverlay/manager/internal/types"
	"titan-ipoverlay/manager/model"

	"github.com/zeromicro/go-zero/core/logx"
)

const (
	NodeAccessPointDefaultKey = "Default"
)

type Location struct {
	Country  string `json:"country"`
	Province string `json:"province"`
	City     string `json:"city"`
	IP       string `json:"ip"`
}

type LocationData struct {
	Location *Location `json:"location"`
}
type LocationResp struct {
	Code int           `json:"code"`
	Data *LocationData `json:"data"`
	Msg  string        `json:"msg"`
}

type GetNodePopLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewGetNodePopLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetNodePopLogic {
	return &GetNodePopLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GetNodePopLogic) GetNodePop(req *types.GetNodePopReq) (resp *types.GetNodePopResp, err error) {
	pop, err := l.allocatePop(req)
	if err != nil {
		return nil, err
	}

	server := l.svcCtx.GetPop(pop.PopConfig.Id)
	if server == nil {
		return nil, fmt.Errorf("not found pop for node %s", req.NodeId)
	}

	getTokenResp, err := server.API.GetNodeAccessToken(l.ctx, &serverapi.GetNodeAccessTokenReq{NodeId: req.NodeId})
	if err != nil {
		return nil, err
	}

	logx.Debugf("GetNodePop, %s accessPoint %s", req.NodeId, pop.WSURL)
	return &types.GetNodePopResp{ServerURL: pop.WSURL, AccessToken: getTokenResp.Token}, nil
}

func (l *GetNodePopLogic) allocatePop(req *types.GetNodePopReq) (*svc.Pop, error) {
	ipValue := l.ctx.Value("Remote-IP")
	ip := ipValue.(string)
	if len(ip) == 0 {
		return nil, fmt.Errorf("can not get remote ip")
	}

	popID, nodeIP, err := model.GetNodePopIP(l.svcCtx.Redis, req.NodeId)
	if err != nil {
		return nil, err
	}

	if len(popID) > 0 {
		pop := l.svcCtx.GetPop(string(popID))
		if pop != nil {
			if ip == string(nodeIP) {
				logx.Debugf("node %s ip %s already exist pop %s", req.NodeId, nodeIP, pop.PopConfig.Id)
				return pop, nil
			}
			logx.Debugf("node %s change ip %s to %s, old pop:%s, will check location info", req.NodeId, string(nodeIP), ip, popID)
		}
	}

	location, err := l.getLocalInfo(ip)
	if err != nil {
		return nil, fmt.Errorf("getLocalInfo failed:%v", err)
	}

	allPops := l.svcCtx.GetAllPops()
	popIDs := make([]string, 0, len(allPops))
	for _, pop := range allPops {
		popIDs = append(popIDs, pop.PopConfig.Id)
	}

	nodeCountMap, err := model.NodeCountOfPops(l.ctx, l.svcCtx.Redis, popIDs)
	if err != nil {
		return nil, err
	}

	// Try same country
	for _, pop := range allPops {
		if pop.Area == location.Country {
			count, ok := nodeCountMap[pop.PopConfig.Id]
			if !ok {
				// If not in redis, assume 0? The original code 'continue's implying skip if no count?
				// Actually model.NodeCountOfPops probably returns map with 0 if key requested.
				// But original logic: `if !ok { continue }`.
				// I'll keep logic.
				continue
			}

			if count >= int64(pop.MaxCount) {
				continue
			}

			if err := model.SetNodePopIP(l.svcCtx.Redis, req.NodeId, pop.PopConfig.Id, ip); err != nil {
				logx.Errorf("allocatePop SetNodePop error %v", err)
			}

			logx.Debugf("new node %s location %v, allocate pop:%s", req.NodeId, location, pop.PopConfig.Id)
			return pop, nil
		}
	}

	// Try default area
	for _, pop := range allPops {
		if pop.Area == l.svcCtx.Config.DefaultArea {
			if err := model.SetNodePopIP(l.svcCtx.Redis, req.NodeId, pop.PopConfig.Id, ip); err != nil {
				logx.Errorf("allocatePop SetNodePop error %v", err)
			}

			logx.Debugf("new node %s location %v not exit, allocate default area %v, allocate pop:%s", req.NodeId, location, l.svcCtx.Config.DefaultArea, pop.PopConfig.Id)
			return pop, nil
		}
	}

	return nil, fmt.Errorf("no pop found for %s, location:%v", req.NodeId, location)
}

func (l *GetNodePopLogic) getLocalInfo(ip string) (*Location, error) {
	client := &http.Client{
		Timeout: 3 * time.Second,
	}

	url := fmt.Sprintf("%s?key=%s&ip=%s&language=en", l.svcCtx.Config.Geo.API, l.svcCtx.Config.Geo.Key, ip)
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bs, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("StatusCode %d, msg:%s", resp.StatusCode, string(bs))
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	locationResp := &LocationResp{}
	err = json.Unmarshal(body, locationResp)
	if err != nil {
		return nil, err
	}

	if locationResp.Code != 0 && locationResp.Code != 200 {
		return nil, fmt.Errorf("code:%d, msg:%s", locationResp.Code, locationResp.Msg)
	}

	return locationResp.Data.Location, nil
}
