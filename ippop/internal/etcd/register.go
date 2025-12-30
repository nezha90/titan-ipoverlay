package etcd

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"titan-ipoverlay/ippop/config"
	"titan-ipoverlay/pkg/etcdtools"
	"titan-ipoverlay/pkg/poptypes"

	"github.com/zeromicro/go-zero/core/logx"
)

type EtcdRegisterService struct {
	register *etcdtools.ServiceRegister
	config   config.Config
}

func NewEtcdRegisterService(config config.Config) *EtcdRegisterService {
	return &EtcdRegisterService{
		config: config,
	}
}

func (s *EtcdRegisterService) Start() {
	if len(s.config.Etcd.Hosts) == 0 {
		return
	}

	// Prepare data
	popConf := poptypes.PopConfig{
		Name:        s.config.Pop.Name,
		Id:          s.config.Pop.Id,
		Area:        s.config.Pop.Area,
		CountryCode: s.config.Pop.CountryCode,
		WSURL:       s.config.Pop.PublicWSAddr,
		MaxCount:    s.config.WS.MaxConns,
	}
	popConf.RpcClient.Target = s.config.Pop.PublicRPCAddr

	// Validate configuration before registration
	if err := popConf.Validate(); err != nil {
		logx.Errorf("Invalid pop configuration: %v", err)
		return
	}

	val, err := json.Marshal(popConf)
	if err != nil {
		logx.Errorf("Failed to marshal pop config: %v", err)
		return
	}

	key := fmt.Sprintf("%sinfo/%s", s.config.Etcd.Key, s.config.Pop.Id)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// discov.EtcdConf has Hosts, Key, User, Pass, etc.
	// etcdtools.NewServiceRegister expects []string endpoints.
	register, err := etcdtools.NewServiceRegister(ctx, s.config.Etcd.Hosts, key, string(val))
	if err != nil {
		logx.Errorf("Failed to register to etcd: %v", err)
		return
	}
	s.register = register
	logx.Infof("Registered pop %s to etcd with key %s", popConf.Id, key)
}

func (s *EtcdRegisterService) Stop() {
	if s.register != nil {
		s.register.Close()
	}
}
