// Package topic 组织机器人业务事件主题及层级订阅匹配规则
package topic

import "strings"

// Match 判断订阅是否覆盖具体事件主题，按双冒号边界匹配子主题
func Match(subscription, actual string) bool {
	return subscription != "" && actual != "" &&
		(actual == subscription || strings.HasPrefix(actual, subscription+"::"))
}
