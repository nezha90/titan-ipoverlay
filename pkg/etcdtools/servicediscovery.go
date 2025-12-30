package etcdtools

import (
	"context"
	"time"

	"github.com/sirupsen/logrus"
	"go.etcd.io/etcd/api/v3/mvccpb"
	clientv3 "go.etcd.io/etcd/client/v3"
)

const (
	requestTimeout = 5 * time.Second
	dialTimeout    = 5 * time.Second
)

// NewServiceDiscovery Creates a new discovery service
func NewServiceDiscovery(endpoints []string, onPut func(key, val string), onDelete func(key string)) *ServiceDiscovery {
	cli, err := clientv3.New(clientv3.Config{
		Endpoints:   endpoints,
		DialTimeout: dialTimeout,
	})
	if err != nil {
		logrus.Fatal(err)
	}

	return &ServiceDiscovery{
		cli:        cli,
		serverList: make(map[string]string),
		OnPut:      onPut,
		OnDelete:   onDelete,
	}
}

// WatchService Initialize service list and watch
func (s *ServiceDiscovery) WatchService(ctx context.Context, prefix string) error {
	ctxWithTimeout, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	// Get existing keys based on prefix
	resp, err := s.cli.Get(ctxWithTimeout, prefix, clientv3.WithPrefix())
	if err != nil {
		return err
	}

	for _, kv := range resp.Kvs {
		s.SetServiceList(string(kv.Key), string(kv.Value))
	}

	// Watch prefix, update changed keys
	go func() {
		s.watcher(context.Background(), prefix)

		logrus.Panic("etcd watch failed")
	}()

	return nil
}

// watcher Watch prefix
func (s *ServiceDiscovery) watcher(ctx context.Context, prefix string) {
	rch := s.cli.Watch(ctx, prefix, clientv3.WithPrefix())
	logrus.Infof("watching prefix:%s now...", prefix)

	for wresp := range rch {
		for _, ev := range wresp.Events {
			switch ev.Type {
			case mvccpb.PUT: // Modify or add
				s.SetServiceList(string(ev.Kv.Key), string(ev.Kv.Value))
			case mvccpb.DELETE: // Delete
				s.DelServiceList(string(ev.Kv.Key))
			}
		}
	}
}

// SetServiceList Add service address
func (s *ServiceDiscovery) SetServiceList(key, val string) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.serverList[key] = val
	logrus.Info("put key :", key, ", val:", val)
	if s.OnPut != nil {
		s.OnPut(key, val)
	}
}

// DelServiceList Delete service address
func (s *ServiceDiscovery) DelServiceList(key string) {
	s.lock.Lock()
	defer s.lock.Unlock()
	delete(s.serverList, key)
	logrus.Info("del key:", key)
	if s.OnDelete != nil {
		s.OnDelete(key)
	}
}

// GetServices Get service addresses
func (s *ServiceDiscovery) GetServices() []string {
	s.lock.Lock()
	defer s.lock.Unlock()
	addrs := make([]string, 0)

	for _, v := range s.serverList {
		addrs = append(addrs, v)
	}
	return addrs
}

// Close Close the service
func (s *ServiceDiscovery) Close() error {
	return s.cli.Close()
}
