package logic

import (
	"context"

	"titan-ipoverlay/manager/internal/svc"
	"titan-ipoverlay/manager/internal/types"
	"titan-ipoverlay/manager/model"
	"titan-ipoverlay/pkg/poptypes"

	"github.com/zeromicro/go-zero/core/logx"
)

type GetPopsLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

func NewGetPopsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPopsLogic {
	return &GetPopsLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

func (l *GetPopsLogic) GetPops() (resp *types.GetPopsResp, err error) {
	allPops := l.svcCtx.GetAllPops()
	popIDs := make([]string, 0, len(allPops))
	pops := make([]*types.Pop, 0, len(allPops))
	for id, pop := range allPops {
		p := &types.Pop{
			PopConfig: poptypes.PopConfig{
				Id:          id,
				Name:        pop.Name,
				Area:        pop.Area,
				CountryCode: pop.CountryCode,
			},
			PopStatus: poptypes.PopStatus{
				CurrentCount: pop.CurrentCount,
			},
			Socks5Addr: pop.Socks5Addr,
		}
		pops = append(pops, p)

		popIDs = append(popIDs, id)
	}

	nodeCountMap, err := model.NodeCountOfPops(l.ctx, l.svcCtx.Redis, popIDs)
	if err != nil {
		return nil, err
	}

	for _, pop := range pops {
		cnt, ok := nodeCountMap[pop.PopConfig.Id]
		if ok {
			pop.TotalNode = int(cnt)
		}
	}

	return &types.GetPopsResp{Pops: pops}, nil
}
