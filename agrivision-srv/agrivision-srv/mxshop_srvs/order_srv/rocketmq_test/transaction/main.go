package main

import (
	"context"
	"fmt"
	"time"

	"github.com/apache/rocketmq-client-go/v2"
	"github.com/apache/rocketmq-client-go/v2/primitive"
	"github.com/apache/rocketmq-client-go/v2/producer"
)

// 定义一个本地事务监听器
type OrderListener struct{}

// 当事务消息发送成功后，将调用此方法执行本地事务。
func (o *OrderListener) ExecuteLocalTransaction(msg *primitive.Message) primitive.LocalTransactionState {
	fmt.Println("开始执行本地逻辑")
	time.Sleep(time.Second * 3)
	// 模拟本地执行逻辑无缘无故失败：代码异常、宕机等
	fmt.Println("执行本地逻辑失败")

	// 最后返回的是 primitive.UnknowState
	// 意思是“我不知道事务是否成功”，RocketMQ 收到这个状态后会等待一段时间后主动回查事务状态，调用消息回查方法CheckLocalTransaction
	return primitive.UnknowState

	// CommitMessageState和RollbackMessageState都不会触发消息回查
}

// 消息回查方法
func (o *OrderListener) CheckLocalTransaction(msg *primitive.MessageExt) primitive.LocalTransactionState {
	fmt.Println("rocketmq的消息回查")
	time.Sleep(time.Second * 15)

	// 根据回查结果返回对应的状态
	// CommitMessageState表示决定提交这条事务消息（消息回查成功）
	// RollbackMessageState表示决定回滚这条事务消息（消息回查失败）
	return primitive.CommitMessageState
}

func main() {
	// 创建事务生产者并绑定 OrderListener，指定 RocketMQ 的 NameServer 地
	p, err := rocketmq.NewTransactionProducer(
		&OrderListener{},
		producer.WithNameServer([]string{"192.168.26.2:9876"}),
	)
	if err != nil {
		panic("生成producer失败")
	}

	if err = p.Start(); err != nil {
		panic("启动producer失败")
	}

	// 创建一条消息，发送事务消息
	// SendMessageInTransaction 成功后，会自动调用 ExecuteLocalTransaction
	res, err := p.SendMessageInTransaction(context.Background(), primitive.NewMessage("TransTopic", []byte("this is transaction message2")))
	if err != nil {
		fmt.Printf("发送失败: %s\n", err)
	} else {
		fmt.Printf("发送成功: %s\n", res.String())
	}

	// 因为 RocketMQ 的消息回查是异步的，为了能模拟消息回查，要让主线程“活着”
	time.Sleep(time.Hour)

	if err = p.Shutdown(); err != nil {
		panic("关闭producer失败")
	}
}
