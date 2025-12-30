package etcdtools

import (
	"context"
	"log"

	"github.com/sirupsen/logrus"
	clientv3 "go.etcd.io/etcd/client/v3"
)

const leaseTTL = 10

// NewServiceRegister Creates a new registration service
func NewServiceRegister(ctx context.Context, endpoints []string, key, value string) (*ServiceRegister, error) {
	cli, err := newEtcdClient(endpoints)
	if err != nil {
		log.Fatal(err)
	}

	ser := &ServiceRegister{
		cli: cli,
		key: key,
		val: value,
	}

	// Apply for lease and set keepalive
	if err := ser.ServiceRegistry(ctx); err != nil {
		return nil, err
	}

	return ser, nil
}

func newEtcdClient(endpoints []string) (*clientv3.Client, error) {
	cli, err := clientv3.New(clientv3.Config{
		Endpoints:   endpoints,
		DialTimeout: dialTimeout,
	})

	return cli, err
}

// ServiceRegistry Set lease
func (s *ServiceRegister) ServiceRegistry(ctx context.Context) error {
	ctxWithTimeout, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	// Set lease time
	lease, err := s.cli.Grant(context.Background(), leaseTTL)
	if err != nil {
		return err
	}

	kv := clientv3.NewKV(s.cli)
	txn := kv.Txn(ctxWithTimeout)

	txn.If(clientv3.Compare(clientv3.CreateRevision(s.key), "=", 0)).
		Then(clientv3.OpPut(s.key, s.val, clientv3.WithLease(lease.ID)))

	txnResp, err := txn.Commit()
	if err != nil {
		return err
	} else if !txnResp.Succeeded {
		// Key exists, let's update it with the new lease
		_, err = s.cli.Put(ctxWithTimeout, s.key, s.val, clientv3.WithLease(lease.ID))
		if err != nil {
			return err
		}
	}

	// Set keepalive, send heartbeats periodically
	keepRespChan, err := s.cli.KeepAlive(context.Background(), lease.ID)
	if err != nil {
		return err
	}

	s.leaseID = lease.ID
	s.keepAliveChan = keepRespChan

	go func() {
		for leaseKeepResp := range s.keepAliveChan {
			logrus.Trace("lease keep alive successful", leaseKeepResp)
		}

		logrus.Panic("Etcd register failed")
	}()

	return nil
}

// UpdateValue updates the value with the same lease
func (s *ServiceRegister) UpdateValue(ctx context.Context, value string) error {
	s.val = value
	_, err := s.cli.Put(ctx, s.key, s.val, clientv3.WithLease(s.leaseID))
	return err
}

func (s *ServiceRegister) GetValue() string {
	return s.val
}

// Close Unregister service
func (s *ServiceRegister) Close() error {
	// Revoke lease
	if _, err := s.cli.Revoke(context.Background(), s.leaseID); err != nil {
		return err
	}
	logrus.Info("lease closed")
	return s.cli.Close()
}
