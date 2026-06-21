package workwx

import (
	"strings"
)

const (
	// MaxUserIDsPerBatch 单批次最大 UserID 数量
	MaxUserIDsPerBatch = 1000
	// MaxPartyIDsPerBatch 单批次最大 PartyID 数量
	MaxPartyIDsPerBatch = 100
	// MaxTagIDsPerBatch 单批次最大 TagID 数量
	MaxTagIDsPerBatch = 100
)

// Recipient 消息收件人定义
type Recipient struct {
	// UserIDs 成员ID列表（消息接收者），超过 1000 个时会自动分批发送
	UserIDs []string
	// PartyIDs 部门ID列表，超过 100 个时会自动分批发送
	PartyIDs []string
	// TagIDs 标签ID列表，超过 100 个时会自动分批发送
	TagIDs []string
	// ChatID 应用关联群聊ID，仅用于【发送消息到群聊会话】
	ChatID string
	// OpenKfID 应用关联客服ID，仅用于【客服发送消息】
	OpenKfID string
	// Code 仅用于【客服发送欢迎语等事件响应消息】
	Code string
}

// isIndividualTargetsEmpty 对非群发收件人字段而言，是否全为空
//
// 文档注释摘抄:
//
// > touser、toparty、totag不能同时为空，后面不再强调。
func (x *Recipient) isIndividualTargetsEmpty() bool {
	return len(x.UserIDs) == 0 && len(x.PartyIDs) == 0 && len(x.TagIDs) == 0
}

// isValidForMessageSend 本结构体是否对【发送应用消息】请求有效
func (x *Recipient) isValidForMessageSend() bool {
	if x.OpenKfID != "" {
		// 这时候你应该用 KfSend 接口
		return false
	}

	if x.Code != "" {
		// 这时候你应该用 KfOnEventSend 接口
		return false
	}

	if x.ChatID != "" {
		// 这时候你应该用 AppchatSend 接口
		return false
	}

	if x.isIndividualTargetsEmpty() {
		// 见这个方法的注释
		return false
	}

	return true
}

// deduplicate 对同批 ID 按首次出现顺序去重，静默处理不抛错
func deduplicate(items []string) []string {
	if len(items) <= 1 {
		return items
	}

	seen := make(map[string]struct{}, len(items))
	result := make([]string, 0, len(items))
	for _, item := range items {
		if _, exists := seen[item]; !exists {
			seen[item] = struct{}{}
			result = append(result, item)
		}
	}
	return result
}

// needsBatching 是否需要分批调用
func (x *Recipient) needsBatching() bool {
	return len(x.UserIDs) > MaxUserIDsPerBatch ||
		len(x.PartyIDs) > MaxPartyIDsPerBatch ||
		len(x.TagIDs) > MaxTagIDsPerBatch
}

// splitIntoBatches 按上限切分成多个批次
// 注意：分批策略是按各字段独立分批，然后取最大批次数，不足的字段复用最后一批
// 这样保证每个单批次内各字段都不超过上限
func (x *Recipient) splitIntoBatches() []*Recipient {
	if !x.needsBatching() {
		x.UserIDs = deduplicate(x.UserIDs)
		x.PartyIDs = deduplicate(x.PartyIDs)
		x.TagIDs = deduplicate(x.TagIDs)
		return []*Recipient{x}
	}

	userIDs := deduplicate(x.UserIDs)
	partyIDs := deduplicate(x.PartyIDs)
	tagIDs := deduplicate(x.TagIDs)

	userBatches := splitSlice(userIDs, MaxUserIDsPerBatch)
	partyBatches := splitSlice(partyIDs, MaxPartyIDsPerBatch)
	tagBatches := splitSlice(tagIDs, MaxTagIDsPerBatch)

	numBatches := max(len(userBatches), len(partyBatches), len(tagBatches))

	batches := make([]*Recipient, 0, numBatches)
	for i := 0; i < numBatches; i++ {
		batch := &Recipient{
			ChatID:   x.ChatID,
			OpenKfID: x.OpenKfID,
			Code:     x.Code,
		}

		if i < len(userBatches) {
			batch.UserIDs = userBatches[i]
		} else if len(userBatches) > 0 {
			batch.UserIDs = userBatches[len(userBatches)-1]
		}

		if i < len(partyBatches) {
			batch.PartyIDs = partyBatches[i]
		} else if len(partyBatches) > 0 {
			batch.PartyIDs = partyBatches[len(partyBatches)-1]
		}

		if i < len(tagBatches) {
			batch.TagIDs = tagBatches[i]
		} else if len(tagBatches) > 0 {
			batch.TagIDs = tagBatches[len(tagBatches)-1]
		}

		batches = append(batches, batch)
	}

	return batches
}

// splitSlice 将切片按批次大小切分
func splitSlice[T any](items []T, batchSize int) [][]T {
	if len(items) == 0 {
		return nil
	}
	if batchSize <= 0 {
		return [][]T{items}
	}

	var batches [][]T
	for i := 0; i < len(items); i += batchSize {
		end := i + batchSize
		if end > len(items) {
			end = len(items)
		}
		batches = append(batches, items[i:end])
	}
	return batches
}

// MessageSendResult 消息发送结果，包含各批次合并后的错误信息
type MessageSendResult struct {
	// InvalidUsers 无效的用户ID列表（合并所有批次）
	InvalidUsers []string
	// InvalidParties 无效的部门ID列表（合并所有批次）
	InvalidParties []string
	// InvalidTags 无效的标签ID列表（合并所有批次）
	InvalidTags []string
}

// HasInvalidIDs 是否存在无效ID
func (r *MessageSendResult) HasInvalidIDs() bool {
	return len(r.InvalidUsers) > 0 || len(r.InvalidParties) > 0 || len(r.InvalidTags) > 0
}

// mergeBatchResponse 合并单批次响应到总结果
func (r *MessageSendResult) mergeBatchResponse(resp *respMessageSend) {
	if resp == nil {
		return
	}

	if resp.InvalidUsers != "" {
		users := strings.Split(resp.InvalidUsers, "|")
		for _, u := range users {
			if u != "" {
				r.InvalidUsers = append(r.InvalidUsers, u)
			}
		}
	}

	if resp.InvalidParties != "" {
		parties := strings.Split(resp.InvalidParties, "|")
		for _, p := range parties {
			if p != "" {
				r.InvalidParties = append(r.InvalidParties, p)
			}
		}
	}

	if resp.InvalidTags != "" {
		tags := strings.Split(resp.InvalidTags, "|")
		for _, t := range tags {
			if t != "" {
				r.InvalidTags = append(r.InvalidTags, t)
			}
		}
	}

	r.InvalidUsers = deduplicate(r.InvalidUsers)
	r.InvalidParties = deduplicate(r.InvalidParties)
	r.InvalidTags = deduplicate(r.InvalidTags)
}

// MessageSendError 消息发送错误，包含所有批次的无效ID汇总
type MessageSendError struct {
	Result *MessageSendResult
	Err    error
}

var _ error = (*MessageSendError)(nil)

func (e *MessageSendError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}

	var parts []string
	if len(e.Result.InvalidUsers) > 0 {
		parts = append(parts, "invalid users: "+strings.Join(e.Result.InvalidUsers, ","))
	}
	if len(e.Result.InvalidParties) > 0 {
		parts = append(parts, "invalid parties: "+strings.Join(e.Result.InvalidParties, ","))
	}
	if len(e.Result.InvalidTags) > 0 {
		parts = append(parts, "invalid tags: "+strings.Join(e.Result.InvalidTags, ","))
	}

	if len(parts) > 0 {
		return "message send partially failed: " + strings.Join(parts, "; ")
	}
	return "message send failed"
}

// Unwrap 支持 errors.Is/As
func (e *MessageSendError) Unwrap() error {
	return e.Err
}

// isValidForAppchatSend 本结构体是否对【发送消息到群聊会话】请求有效
func (x *Recipient) isValidForAppchatSend() bool {
	if x.OpenKfID != "" {
		// 这时候你应该用 KfSend 接口
		return false
	}

	if x.Code != "" {
		// 这时候你应该用 KfOnEventSend 接口
		return false
	}

	if !x.isIndividualTargetsEmpty() {
		return false
	}

	return x.ChatID != ""
}

// isValidForKfSend 本结构体是否对【客服发送消息】请求有效
func (x *Recipient) isValidForKfSend() bool {
	if x.Code != "" {
		// 这时候你应该用 KfOnEventSend 接口
		return false
	}

	if len(x.UserIDs) == 0 {
		return false
	}

	return x.OpenKfID != ""
}

// isValidForKfOnEventSend 本结构体是否对【客服发送欢迎语等事件响应消息】请求有效
func (x *Recipient) isValidForKfOnEventSend() bool {
	return x.Code != ""
}
