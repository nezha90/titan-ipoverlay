package ws

import (
	"sync"
	"titan-ipoverlay/ippop/ws/pb"
)

var (
	// Message 对象池
	messagePool = sync.Pool{
		New: func() interface{} {
			return &pb.Message{}
		},
	}

	// CreateSessionReply 对象池
	createSessionReplyPool = sync.Pool{
		New: func() interface{} {
			return &pb.CreateSessionReply{}
		},
	}

	// DestAddr 对象池
	destAddrPool = sync.Pool{
		New: func() interface{} {
			return &pb.DestAddr{}
		},
	}
)

// GetMessage 从池中获取 Message 对象
func GetMessage() *pb.Message {
	msg := messagePool.Get().(*pb.Message)
	// 重置对象状态
	msg.Reset()
	return msg
}

// PutMessage 将 Message 对象归还到池中
func PutMessage(msg *pb.Message) {
	if msg != nil {
		messagePool.Put(msg)
	}
}

// GetCreateSessionReply 从池中获取 CreateSessionReply 对象
func GetCreateSessionReply() *pb.CreateSessionReply {
	reply := createSessionReplyPool.Get().(*pb.CreateSessionReply)
	reply.Reset()
	return reply
}

// PutCreateSessionReply 将 CreateSessionReply 对象归还到池中
func PutCreateSessionReply(reply *pb.CreateSessionReply) {
	if reply != nil {
		createSessionReplyPool.Put(reply)
	}
}

// GetDestAddr 从池中获取 DestAddr 对象
func GetDestAddr() *pb.DestAddr {
	addr := destAddrPool.Get().(*pb.DestAddr)
	addr.Reset()
	return addr
}

// PutDestAddr 将 DestAddr 对象归还到池中
func PutDestAddr(addr *pb.DestAddr) {
	if addr != nil {
		destAddrPool.Put(addr)
	}
}
