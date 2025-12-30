package svc

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"titan-ipoverlay/ippop/rpc/serverapi"
	"titan-ipoverlay/manager/internal/config"
	"titan-ipoverlay/pkg/etcdtools"
	"titan-ipoverlay/pkg/poptypes"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

type Pop struct {
	poptypes.PopConfig
	poptypes.PopStatus
	API        serverapi.ServerAPI
	Socks5Addr string
}

type ServiceContext struct {
	Config        config.Config
	Redis         *redis.Redis
	JwtMiddleware rest.Middleware
	pops          map[string]*Pop
	popLock       sync.RWMutex
}

func NewServiceContext(c config.Config) *ServiceContext {
	redis := redis.MustNewRedis(c.Redis)
	s := &ServiceContext{
		Config: c,
		Redis:  redis,
		pops:   make(map[string]*Pop),
	}

	// Initialize static pops
	newPops := newPops(c)
	for k, v := range newPops {
		s.pops[k] = v
	}

	// Initialize Etcd Service Discovery if configured
	if len(c.Etcd.Endpoints) > 0 {
		sd := etcdtools.NewServiceDiscovery(c.Etcd.Endpoints, s.onPopAdd, s.onPopDelete)
		// Run WatchService in a goroutine so it doesn't block startup if etcd is slow?
		// But we strictly want to load pops?
		// WatchService implementation: Get existing keys (blocking), then spawn watcher (non-blocking).
		// So checking error is good.
		err := sd.WatchService(context.Background(), c.Etcd.KeyPrefix)
		if err != nil {
			logx.Errorf("Failed to watch etcd: %v", err)
		}
	}

	return s
}

func (s *ServiceContext) onPopAdd(key, val string) {
	logx.Infof("Pop added/updated: %s", key)

	if strings.Contains(key, "/status/") {
		s.handlePopStatusUpdate(key, val)
		return
	}

	if strings.Contains(key, "/info/") {
		s.handlePopInfoUpdate(key, val)
		return
	}

	// Legacy support: if key does not contain /info/ or /status/, treat as full config (info)
	// This covers the case where KeyPrefix is /titan/pops/ and key is /titan/pops/pop-id
	//s.handlePopInfoUpdate(key, val)
}

func (s *ServiceContext) handlePopStatusUpdate(key, val string) {
	var status poptypes.PopStatus
	if err := json.Unmarshal([]byte(val), &status); err != nil {
		logx.Errorf("Invalid pop status from key %s: %v", key, err)
		return
	}

	s.popLock.Lock()
	defer s.popLock.Unlock()
	if p, ok := s.pops[status.Id]; ok {
		p.CurrentCount = status.CurrentCount
	}
}

func (s *ServiceContext) handlePopInfoUpdate(key, val string) {
	var popConfig poptypes.PopConfig
	err := json.Unmarshal([]byte(val), &popConfig)
	if err != nil {
		logx.Debugf("Skipping invalid/legacy pop config from key %s: %v. Value: %s", key, err, val)
		return
	}

	if err := popConfig.Validate(); err != nil {
		logx.Errorf("Invalid pop config from key %s: %v", key, err)
		return
	}

	// Create RPC Client
	// Note: poptypes.PopConfig has RpcClient.Target. config.Pop had RpcClient which was zrpc.RpcClientConf.
	// We need to construct zrpc.RpcClientConf from the Target.
	clientConf := zrpc.RpcClientConf{
		Target: popConfig.RpcClient.Target,
	}

	api := serverapi.NewServerAPI(zrpc.MustNewClient(clientConf))

	// Try to get server info, with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp, err := api.GetServerInfo(ctx, &serverapi.Empty{})
	socks5Addr := ""
	if err != nil {
		logx.Errorf("Failed to get server info for pop %s: %v", popConfig.Id, err)
	} else {
		socks5Addr = resp.Socks5Addr
	}

	s.popLock.Lock()
	defer s.popLock.Unlock()

	// Preserve existing dynamic data if updating info
	var currentStatus poptypes.PopStatus
	if old, ok := s.pops[popConfig.Id]; ok {
		currentStatus = old.PopStatus
	}

	p := &Pop{
		PopConfig:  popConfig,
		PopStatus:  currentStatus,
		API:        api,
		Socks5Addr: socks5Addr,
	}

	s.pops[popConfig.Id] = p
	logx.Infof("Added/Updated pop info in memory: %s", popConfig.Id)
}

func (s *ServiceContext) onPopDelete(key string) {
	logx.Infof("Pop deleted: %s", key)

	if strings.Contains(key, "/status/") {
		return
	}

	if strings.Contains(key, "/info/") {
		parts := strings.Split(key, "/info/")
		if len(parts) == 2 {
			s.RemovePop(parts[1])
			return
		}
	}

	// Legacy or direct key match
	prefix := s.Config.Etcd.KeyPrefix
	if strings.HasPrefix(key, prefix) {
		id := strings.TrimPrefix(key, prefix)
		// Avoid deleting if it was actually a path like info/ID but somehow fell through (unlikely with above checks)
		if !strings.Contains(id, "/") {
			s.RemovePop(id)
		}
	} else {
		logx.Debugf("Deleted key %s does not match prefix %s", key, prefix)
	}
}

func (s *ServiceContext) AddPop(id string, p *Pop) {
	s.popLock.Lock()
	defer s.popLock.Unlock()
	s.pops[id] = p
	logx.Infof("Added pop to memory: %s", id)
}

func (s *ServiceContext) RemovePop(id string) {
	s.popLock.Lock()
	defer s.popLock.Unlock()
	delete(s.pops, id)
	logx.Infof("Removed pop from memory: %s", id)
}

func (s *ServiceContext) GetPop(id string) *Pop {
	s.popLock.RLock()
	defer s.popLock.RUnlock()
	return s.pops[id]
}

func (s *ServiceContext) GetAllPops() map[string]*Pop {
	s.popLock.RLock()
	defer s.popLock.RUnlock()
	// Return copy
	cp := make(map[string]*Pop, len(s.pops))
	for k, v := range s.pops {
		cp[k] = v
	}
	return cp
}

// TODO: can not get server info in here, server may be stop
func newPops(c config.Config) map[string]*Pop {
	servers := make(map[string]*Pop)
	for _, pop := range c.Pops {
		api := serverapi.NewServerAPI(zrpc.MustNewClient(pop.RpcClient))
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		resp, err := api.GetServerInfo(ctx, &serverapi.Empty{})
		cancel()

		if err != nil {
			// Previously this was panic. Now we just log warning?
			// The original code was panic, implying strict start up.
			// I'll keep it strict for static config.
			panic("Get server info failed:" + err.Error())
		}

		servers[pop.Id] = &Pop{
			PopConfig: poptypes.PopConfig{
				Id:          pop.Id,
				Name:        pop.Name,
				Area:        pop.Area,
				CountryCode: pop.CountryCode,
				WSURL:       pop.WSURL,
				MaxCount:    pop.MaxCount,
				RpcClient: struct {
					Target string `json:"target"`
				}{Target: pop.RpcClient.Target},
			},
			API:        api,
			Socks5Addr: resp.Socks5Addr,
		}
	}
	return servers
}
