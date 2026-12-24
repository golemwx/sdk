package business

import (
	"reflect"
	"slices"
	"testing"

	miniappability "github.com/golemwx/sdk/business/miniapp"
	momentsability "github.com/golemwx/sdk/business/moments"
	officialability "github.com/golemwx/sdk/business/official"
	paymentability "github.com/golemwx/sdk/business/payment"
	userability "github.com/golemwx/sdk/business/user"
)

// TestAdditionalAbilityContracts 验证新增公开接口与 frame 已使用的 Core 能力方法一致
func TestAdditionalAbilityContracts(test *testing.T) {
	contracts := []struct {
		name    string       // 业务域名称
		target  reflect.Type // 公开能力接口
		methods []string     // 预期方法集合
	}{
		{
			name:   "miniapp",
			target: reflect.TypeFor[miniappability.Ability](),
			methods: []string{
				"AddAvatar", "AddMobile", "AddRecord", "CheckVerifyCode", "CloudCallFunction",
				"DelMobile", "GetAllMobile", "GetRandomAvatar", "GetRecord", "GetRuntimeSession",
				"GetSessionQRCode", "GetUserOpenID", "JSLogin", "OauthSdkApp", "OperateWxData",
				"QrcodeAuthLogin", "SendVerifyCode", "ThirdAppGrant", "UploadAvatarImg",
			},
		},
		{
			name:   "moments",
			target: reflect.TypeFor[momentsability.Ability](),
			methods: []string{
				"Comment", "Delete", "Detail", "Operate", "Post", "SetPrivacy", "Sync", "Timeline", "UserPage",
			},
		},
		{
			name:   "official",
			target: reflect.TypeFor[officialability.Ability](),
			methods: []string{
				"Follow", "JSAPIPreVerify", "LikeArticle", "MpGetA8Key", "OauthAuthorize", "Quit", "ReadArticle",
			},
		},
		{
			name:   "payment",
			target: reflect.TypeFor[paymentability.Ability](),
			methods: []string{
				"CollectMoney", "GeneratePayQCode", "GetBankCardList", "GrabHongBao", "QueryHongBaoDetail", "QueryHongBaoList",
			},
		},
		{
			name:   "user",
			target: reflect.TypeFor[userability.Ability](),
			methods: []string{
				"DelSafeDevice", "GetProfile", "GetQRCode", "GetSafetyInfo", "ReportMotion", "SetAlias", "SetPrivacy", "UpdateProfile", "UploadAvatar",
			},
		},
	}
	for _, contract := range contracts {
		test.Run(contract.name, func(test *testing.T) {
			actual := make([]string, contract.target.NumMethod())
			for index := range actual {
				actual[index] = contract.target.Method(index).Name
			}
			if !slices.Equal(actual, contract.methods) {
				test.Fatalf("%s 公开方法与已核对能力不一致：%v", contract.name, actual)
			}
		})
	}
}
