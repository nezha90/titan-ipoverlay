package etcdtools

import (
	"sync"

	clientv3 "go.etcd.io/etcd/client/v3"
)

// ServiceRegister Create lease registration service
type ServiceRegister struct {
	cli           *clientv3.Client
	leaseID       clientv3.LeaseID
	keepAliveChan <-chan *clientv3.LeaseKeepAliveResponse
	key           string
	val           string
}

type ServiceDiscovery struct {
	cli        *clientv3.Client  // etcd client
	serverList map[string]string // service list
	lock       sync.Mutex
	OnPut      func(key, val string)
	OnDelete   func(key string)
}
