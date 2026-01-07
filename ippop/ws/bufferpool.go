package ws

import "sync"

const (
	// 不同大小的 buffer 池
	smallBufferSize  = 4096  // 4KB - 用于常规 TCP 读取
	mediumBufferSize = 16384 // 16KB - 用于大数据传输
	largeBufferSize  = 65536 // 64KB - 用于批量数据
)

var (
	// 小 buffer 池 (4KB)
	smallBufferPool = sync.Pool{
		New: func() interface{} {
			buf := make([]byte, smallBufferSize)
			return &buf
		},
	}

	// 中等 buffer 池 (16KB)
	mediumBufferPool = sync.Pool{
		New: func() interface{} {
			buf := make([]byte, mediumBufferSize)
			return &buf
		},
	}

	// 大 buffer 池 (64KB)
	largeBufferPool = sync.Pool{
		New: func() interface{} {
			buf := make([]byte, largeBufferSize)
			return &buf
		},
	}
)

// GetBuffer 从池中获取指定大小的 buffer
func GetBuffer(size int) *[]byte {
	if size <= smallBufferSize {
		return smallBufferPool.Get().(*[]byte)
	} else if size <= mediumBufferSize {
		return mediumBufferPool.Get().(*[]byte)
	}
	return largeBufferPool.Get().(*[]byte)
}

// PutBuffer 将 buffer 归还到池中
func PutBuffer(buf *[]byte) {
	if buf == nil {
		return
	}

	size := cap(*buf)
	if size == smallBufferSize {
		smallBufferPool.Put(buf)
	} else if size == mediumBufferSize {
		mediumBufferPool.Put(buf)
	} else if size == largeBufferSize {
		largeBufferPool.Put(buf)
	}
	// 其他大小的 buffer 不归还，让 GC 回收
}

// GetSmallBuffer 获取 4KB buffer (最常用)
func GetSmallBuffer() *[]byte {
	return smallBufferPool.Get().(*[]byte)
}

// PutSmallBuffer 归还 4KB buffer
func PutSmallBuffer(buf *[]byte) {
	if buf != nil && cap(*buf) == smallBufferSize {
		smallBufferPool.Put(buf)
	}
}
