package workwx

import (
	"fmt"
	"testing"

	c "github.com/smartystreets/goconvey/convey"
)

func TestRecipientValidation(t *testing.T) {

	manyStringsFactory := func(n int) []string {
		result := make([]string, n)
		for i := 0; i < n; i++ {
			result[i] = fmt.Sprintf("x%d", i)
		}
		return result
	}

	c.Convey("Recipient 校验逻辑", t, func() {
		a := Recipient{}

		c.Reset(func() {
			a = Recipient{}
		})

		c.Convey("正向用例", func() {
			c.Convey("发给单个用户", func() {
				a.UserIDs = []string{"foo"}

				c.Convey("应该只通过 isValidForMessageSend 校验", func() {
					c.So(a.isValidForMessageSend(), c.ShouldBeTrue)
					c.So(a.isValidForAppchatSend(), c.ShouldBeFalse)
				})
			})

			c.Convey("发给 1000 个用户", func() {
				a.UserIDs = manyStringsFactory(1000)

				c.Convey("应该只通过 isValidForMessageSend 校验", func() {
					c.So(a.isValidForMessageSend(), c.ShouldBeTrue)
					c.So(a.isValidForAppchatSend(), c.ShouldBeFalse)
				})
			})

			c.Convey("发给 1001 个用户（支持自动分批）", func() {
				a.UserIDs = manyStringsFactory(1001)

				c.Convey("应该通过 isValidForMessageSend 校验（自动分批）", func() {
					c.So(a.isValidForMessageSend(), c.ShouldBeTrue)
					c.So(a.needsBatching(), c.ShouldBeTrue)
				})
			})

			c.Convey("发给单个部门", func() {
				a.PartyIDs = []string{"foo"}

				c.Convey("应该只通过 isValidForMessageSend 校验", func() {
					c.So(a.isValidForMessageSend(), c.ShouldBeTrue)
					c.So(a.isValidForAppchatSend(), c.ShouldBeFalse)
				})
			})

			c.Convey("发给 100 个部门", func() {
				a.PartyIDs = manyStringsFactory(100)

				c.Convey("应该只通过 isValidForMessageSend 校验", func() {
					c.So(a.isValidForMessageSend(), c.ShouldBeTrue)
					c.So(a.isValidForAppchatSend(), c.ShouldBeFalse)
				})
			})

			c.Convey("发给 101 个部门（支持自动分批）", func() {
				a.PartyIDs = manyStringsFactory(101)

				c.Convey("应该通过 isValidForMessageSend 校验（自动分批）", func() {
					c.So(a.isValidForMessageSend(), c.ShouldBeTrue)
					c.So(a.needsBatching(), c.ShouldBeTrue)
				})
			})

			c.Convey("发给单个标签", func() {
				a.TagIDs = []string{"foo"}

				c.Convey("应该只通过 isValidForMessageSend 校验", func() {
					c.So(a.isValidForMessageSend(), c.ShouldBeTrue)
					c.So(a.isValidForAppchatSend(), c.ShouldBeFalse)
				})
			})

			c.Convey("发给 100 个标签", func() {
				a.TagIDs = manyStringsFactory(100)

				c.Convey("应该只通过 isValidForMessageSend 校验", func() {
					c.So(a.isValidForMessageSend(), c.ShouldBeTrue)
					c.So(a.isValidForAppchatSend(), c.ShouldBeFalse)
				})
			})

			c.Convey("发给 101 个标签（支持自动分批）", func() {
				a.TagIDs = manyStringsFactory(101)

				c.Convey("应该通过 isValidForMessageSend 校验（自动分批）", func() {
					c.So(a.isValidForMessageSend(), c.ShouldBeTrue)
					c.So(a.needsBatching(), c.ShouldBeTrue)
				})
			})

			c.Convey("发给 chatid", func() {
				a.ChatID = "foo"

				c.Convey("应该只通过 isValidForAppchatSend 校验", func() {
					c.So(a.isValidForMessageSend(), c.ShouldBeFalse)
					c.So(a.isValidForAppchatSend(), c.ShouldBeTrue)
				})
			})

			c.Convey("发给单个用户和单个部门", func() {
				a.UserIDs = []string{"foo"}
				a.PartyIDs = []string{"bar"}

				c.Convey("应该只通过 isValidForMessageSend 校验", func() {
					c.So(a.isValidForMessageSend(), c.ShouldBeTrue)
					c.So(a.isValidForAppchatSend(), c.ShouldBeFalse)
				})
			})
		})

		c.Convey("反向用例", func() {
			c.Convey("空 Recipient", func() {
				c.Convey("不应该通过校验", func() {
					c.So(a.isValidForMessageSend(), c.ShouldBeFalse)
					c.So(a.isValidForAppchatSend(), c.ShouldBeFalse)
				})
			})

			c.Convey("发给 chatid 和单个用户", func() {
				a.UserIDs = []string{"foo"}
				a.ChatID = "bar"

				c.Convey("不应该通过校验", func() {
					c.So(a.isValidForMessageSend(), c.ShouldBeFalse)
					c.So(a.isValidForAppchatSend(), c.ShouldBeFalse)
				})
			})
		})
	})
}

func TestDeduplicate(t *testing.T) {
	c.Convey("ID 去重逻辑", t, func() {
		c.Convey("空列表", func() {
			result := deduplicate([]string{})
			c.So(len(result), c.ShouldEqual, 0)
		})

		c.Convey("单个元素", func() {
			result := deduplicate([]string{"a"})
			c.So(result, c.ShouldResemble, []string{"a"})
		})

		c.Convey("无重复元素", func() {
			result := deduplicate([]string{"a", "b", "c"})
			c.So(result, c.ShouldResemble, []string{"a", "b", "c"})
		})

		c.Convey("有重复元素，按首次出现顺序去重", func() {
			result := deduplicate([]string{"a", "b", "a", "c", "b"})
			c.So(result, c.ShouldResemble, []string{"a", "b", "c"})
		})

		c.Convey("全部重复", func() {
			result := deduplicate([]string{"a", "a", "a"})
			c.So(result, c.ShouldResemble, []string{"a"})
		})
	})
}

func TestSplitSlice(t *testing.T) {
	c.Convey("切片分批逻辑", t, func() {
		c.Convey("空切片", func() {
			result := splitSlice([]string{}, 10)
			c.So(result, c.ShouldBeNil)
		})

		c.Convey("小于批次大小", func() {
			result := splitSlice([]string{"a", "b", "c"}, 10)
			c.So(len(result), c.ShouldEqual, 1)
			c.So(result[0], c.ShouldResemble, []string{"a", "b", "c"})
		})

		c.Convey("正好等于批次大小", func() {
			result := splitSlice([]string{"a", "b", "c"}, 3)
			c.So(len(result), c.ShouldEqual, 1)
			c.So(result[0], c.ShouldResemble, []string{"a", "b", "c"})
		})

		c.Convey("超过批次大小，正好整除", func() {
			result := splitSlice([]string{"a", "b", "c", "d", "e", "f"}, 2)
			c.So(len(result), c.ShouldEqual, 3)
			c.So(result[0], c.ShouldResemble, []string{"a", "b"})
			c.So(result[1], c.ShouldResemble, []string{"c", "d"})
			c.So(result[2], c.ShouldResemble, []string{"e", "f"})
		})

		c.Convey("超过批次大小，不整除", func() {
			result := splitSlice([]string{"a", "b", "c", "d", "e"}, 2)
			c.So(len(result), c.ShouldEqual, 3)
			c.So(result[0], c.ShouldResemble, []string{"a", "b"})
			c.So(result[1], c.ShouldResemble, []string{"c", "d"})
			c.So(result[2], c.ShouldResemble, []string{"e"})
		})
	})
}

func TestSplitIntoBatches(t *testing.T) {
	c.Convey("Recipient 分批逻辑", t, func() {
		c.Convey("不需要分批的情况", func() {
			r := &Recipient{
				UserIDs:  []string{"u1", "u2"},
				PartyIDs: []string{"p1"},
				TagIDs:   []string{"t1"},
			}
			batches := r.splitIntoBatches()
			c.So(len(batches), c.ShouldEqual, 1)
			c.So(batches[0].UserIDs, c.ShouldResemble, []string{"u1", "u2"})
			c.So(batches[0].PartyIDs, c.ShouldResemble, []string{"p1"})
			c.So(batches[0].TagIDs, c.ShouldResemble, []string{"t1"})
		})

		c.Convey("UserIDs 超过上限需要分批", func() {
			userIDs := make([]string, 1500)
			for i := 0; i < 1500; i++ {
				userIDs[i] = fmt.Sprintf("u%d", i)
			}
			r := &Recipient{
				UserIDs:  userIDs,
				PartyIDs: []string{"p1"},
				TagIDs:   []string{"t1"},
			}
			batches := r.splitIntoBatches()
			c.So(len(batches), c.ShouldEqual, 2)
			c.So(len(batches[0].UserIDs), c.ShouldEqual, 1000)
			c.So(len(batches[1].UserIDs), c.ShouldEqual, 500)
			c.So(batches[0].PartyIDs, c.ShouldResemble, []string{"p1"})
			c.So(batches[1].PartyIDs, c.ShouldResemble, []string{"p1"})
		})

		c.Convey("PartyIDs 超过上限需要分批", func() {
			partyIDs := make([]string, 150)
			for i := 0; i < 150; i++ {
				partyIDs[i] = fmt.Sprintf("p%d", i)
			}
			r := &Recipient{
				UserIDs:  []string{"u1"},
				PartyIDs: partyIDs,
				TagIDs:   []string{"t1"},
			}
			batches := r.splitIntoBatches()
			c.So(len(batches), c.ShouldEqual, 2)
			c.So(len(batches[0].PartyIDs), c.ShouldEqual, 100)
			c.So(len(batches[1].PartyIDs), c.ShouldEqual, 50)
		})

		c.Convey("多字段同时超过上限，取最大批次数", func() {
			userIDs := make([]string, 2500)
			partyIDs := make([]string, 150)
			for i := 0; i < 2500; i++ {
				userIDs[i] = fmt.Sprintf("u%d", i)
			}
			for i := 0; i < 150; i++ {
				partyIDs[i] = fmt.Sprintf("p%d", i)
			}
			r := &Recipient{
				UserIDs:  userIDs,
				PartyIDs: partyIDs,
				TagIDs:   []string{"t1"},
			}
			batches := r.splitIntoBatches()
			c.So(len(batches), c.ShouldEqual, 3)
		})

		c.Convey("自动去重", func() {
			r := &Recipient{
				UserIDs:  []string{"u1", "u2", "u1", "u3"},
				PartyIDs: []string{"p1", "p1"},
				TagIDs:   []string{"t1"},
			}
			batches := r.splitIntoBatches()
			c.So(len(batches), c.ShouldEqual, 1)
			c.So(batches[0].UserIDs, c.ShouldResemble, []string{"u1", "u2", "u3"})
			c.So(batches[0].PartyIDs, c.ShouldResemble, []string{"p1"})
		})
	})
}

func TestMessageSendResultMerge(t *testing.T) {
	c.Convey("消息发送结果合并逻辑", t, func() {
		c.Convey("合并单个响应", func() {
			result := &MessageSendResult{}
			resp := &respMessageSend{
				InvalidUsers:   "user1|user2",
				InvalidParties: "party1",
				InvalidTags:    "tag1|tag2",
			}
			result.mergeBatchResponse(resp)
			c.So(result.InvalidUsers, c.ShouldResemble, []string{"user1", "user2"})
			c.So(result.InvalidParties, c.ShouldResemble, []string{"party1"})
			c.So(result.InvalidTags, c.ShouldResemble, []string{"tag1", "tag2"})
		})

		c.Convey("合并多个响应，自动去重", func() {
			result := &MessageSendResult{}
			resp1 := &respMessageSend{
				InvalidUsers:   "user1|user2",
				InvalidParties: "party1",
			}
			resp2 := &respMessageSend{
				InvalidUsers:   "user2|user3",
				InvalidParties: "party1|party2",
			}
			result.mergeBatchResponse(resp1)
			result.mergeBatchResponse(resp2)
			c.So(result.InvalidUsers, c.ShouldResemble, []string{"user1", "user2", "user3"})
			c.So(result.InvalidParties, c.ShouldResemble, []string{"party1", "party2"})
		})

		c.Convey("HasInvalidIDs 正确判断", func() {
			result1 := &MessageSendResult{}
			c.So(result1.HasInvalidIDs(), c.ShouldBeFalse)

			result2 := &MessageSendResult{InvalidUsers: []string{"user1"}}
			c.So(result2.HasInvalidIDs(), c.ShouldBeTrue)

			result3 := &MessageSendResult{InvalidParties: []string{"party1"}}
			c.So(result3.HasInvalidIDs(), c.ShouldBeTrue)

			result4 := &MessageSendResult{InvalidTags: []string{"tag1"}}
			c.So(result4.HasInvalidIDs(), c.ShouldBeTrue)
		})
	})
}
