package etcd

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"titan-ipoverlay/ippop/config"
	"titan-ipoverlay/ippop/ws"
	"titan-ipoverlay/pkg/etcdtools"
	"titan-ipoverlay/pkg/poptypes"

	"github.com/zeromicro/go-zero/core/logx"
)

type EtcdStatusRegisterService struct {
	register *etcdtools.ServiceRegister
	config   config.Config
	tunMgr   *ws.TunnelManager
	stop     chan struct{}
}

func NewEtcdStatusRegisterService(config config.Config, tunMgr *ws.TunnelManager) *EtcdStatusRegisterService {
	return &EtcdStatusRegisterService{
		config: config,
		tunMgr: tunMgr,
		stop:   make(chan struct{}),
	}
}

func (s *EtcdStatusRegisterService) Start() {
	if len(s.config.Etcd.Hosts) == 0 {
		return
	}

	key := fmt.Sprintf("%sstatus/%s", s.config.Etcd.Key, s.config.Pop.Id)

	status := poptypes.PopStatus{
		Id:           s.config.Pop.Id,
		CurrentCount: s.tunMgr.GetConnectionCount(),
	}

	val, err := json.Marshal(status)
	if err != nil {
		logx.Errorf("Failed to marshal pop status: %v", err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	register, err := etcdtools.NewServiceRegister(ctx, s.config.Etcd.Hosts, key, string(val))
	if err != nil {
		logx.Errorf("Failed to register status to etcd: %v", err)
		return
	}
	s.register = register
	logx.Infof("Registered pop status %s to etcd with key %s", status.Id, key)

	go s.updateLoop()
}

func (s *EtcdStatusRegisterService) Stop() {
	close(s.stop)
	if s.register != nil {
		s.register.Close()
	}
}

func (s *EtcdStatusRegisterService) updateLoop() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-s.stop:
			return
		case <-ticker.C:
			status := poptypes.PopStatus{
				Id:           s.config.Pop.Id,
				CurrentCount: s.tunMgr.GetConnectionCount(),
			}

			val, err := json.Marshal(status)
			if err != nil {
				logx.Errorf("Failed to marshal pop status: %v", err)
				continue
			}

			// Optimistic check: if value hasn't changed, skip update.
			// Note: ServiceRegister stores the last value in s.val.
			// However, s.register is *etcdtools.ServiceRegister which is in another package.
			// We need to check if we can access the current value or track it locally.
			// Since we can't easily access s.register.val (it's unexported or we don't want to rely on it),
			// let's track the last registered value in this struct or just compare here.
			// But wait, ServiceRegister exposes s.val? No, s.val is unexported in the snippet above (line 23: val string).
			// So we should track it in EtcdStatusRegisterService or just assume checking string equality is enough.

			// Actually, s.register.UpdateValue updates s.val.
			// So good practice:
			if string(val) == s.register.GetValue() {
				continue
			}

			if err := s.register.UpdateValue(context.Background(), string(val)); err != nil {
				logx.Errorf("Failed to update etcd status value: %v", err)
			}
		}
	}
}
