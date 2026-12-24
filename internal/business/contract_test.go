package business

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	miniappability "github.com/golemwx/sdk/business/miniapp"
	momentsability "github.com/golemwx/sdk/business/moments"
	officialability "github.com/golemwx/sdk/business/official"
	paymentability "github.com/golemwx/sdk/business/payment"
	userability "github.com/golemwx/sdk/business/user"
)

// methodSignatures 按方法顺序提取名称、参数类型和返回类型
func methodSignatures(target reflect.Type) []string {
	signatures := make([]string, target.NumMethod())
	for index := range signatures {
		method := target.Method(index)
		signatures[index] = method.Name + strings.TrimPrefix(method.Type.String(), "func")
	}
	return signatures
}

// TestAdditionalAbilityContracts 验证新增公开接口与 frame 已使用的 Core 能力方法一致
func TestAdditionalAbilityContracts(test *testing.T) {
	contracts := []struct {
		name       string       // 业务域名称
		target     reflect.Type // 公开能力接口
		signatures []string     // 预期方法顺序与完整签名
	}{
		{
			name:   "miniapp",
			target: reflect.TypeFor[miniappability.Ability](),
			signatures: []string{
				"AddAvatar(context.Context, string, string, string) error",
				"AddMobile(context.Context, string, string, string) (*miniapptype.VerifyCodeResult, error)",
				"AddRecord(context.Context, string) error",
				"CheckVerifyCode(context.Context, string, string, string, int32) (*miniapptype.VerifyCodeResult, error)",
				"CloudCallFunction(context.Context, string, []uint8) (*miniapptype.JSOperateResult, error)",
				"DelMobile(context.Context, string, string) error",
				"GetAllMobile(context.Context, string) ([]*miniapptype.PhoneItem, error)",
				"GetRandomAvatar(context.Context, string) (*miniapptype.RandomAvatar, error)",
				"GetRecord(context.Context) (*miniapptype.UsageRecord, error)",
				"GetRuntimeSession(context.Context, string) (*miniapptype.RuntimeSession, error)",
				"GetSessionQRCode(context.Context, *miniapptype.SessionQRCodeParams) (string, error)",
				"GetUserOpenID(context.Context, string, string) (*miniapptype.UserOpenID, error)",
				"JSLogin(context.Context, string) (*miniapptype.JSLoginResult, error)",
				"OauthSdkApp(context.Context, *miniapptype.OauthSdkAppParams) (*miniapptype.SDKAuthResult, error)",
				"OperateWxData(context.Context, string, []uint8, int32) (*miniapptype.JSOperateResult, error)",
				"QrcodeAuthLogin(context.Context, string) (string, error)",
				"SendVerifyCode(context.Context, string, string, int32) (*miniapptype.VerifyCodeSent, error)",
				"ThirdAppGrant(context.Context, *miniapptype.ThirdAppGrantParams) (string, error)",
				"UploadAvatarImg(context.Context, string, []uint8) (*miniapptype.AvatarImageResult, error)",
			},
		},
		{
			name:   "moments",
			target: reflect.TypeFor[momentsability.Ability](),
			signatures: []string{
				"Comment(context.Context, *momentstype.CommentParams) (*momentstype.CommentResult, error)",
				"Delete(context.Context, uint64) (*momentstype.OperateResult, error)",
				"Detail(context.Context, uint64) (*momentstype.DetailResult, error)",
				"Operate(context.Context, []*momentstype.Operation) (*momentstype.OperateResult, error)",
				"Post(context.Context, *momentstype.PostParams) (*momentstype.PostResult, error)",
				"SetPrivacy(context.Context, uint64, bool) (*momentstype.OperateResult, error)",
				"Sync(context.Context, []uint8) (*momentstype.SyncResult, error)",
				"Timeline(context.Context, *momentstype.TimelineParams) (*momentstype.TimelineResult, error)",
				"UserPage(context.Context, *momentstype.UserPageParams) (*momentstype.UserPageResult, error)",
			},
		},
		{
			name:   "official",
			target: reflect.TypeFor[officialability.Ability](),
			signatures: []string{
				"Follow(context.Context, string) (*officialtype.VerifyResult, error)",
				"JSAPIPreVerify(context.Context, *officialtype.JSAPIPreVerifyParams) (*officialtype.JSAPIPreVerifyResult, error)",
				"LikeArticle(context.Context, string) (*officialtype.ArticleResult, error)",
				"MpGetA8Key(context.Context, string) (*officialtype.A8KeyResult, error)",
				"OauthAuthorize(context.Context, *officialtype.OAuthParams) (*officialtype.OAuthResult, error)",
				"Quit(context.Context, string) (*officialtype.OperateResult, error)",
				"ReadArticle(context.Context, string) (*officialtype.ArticleResult, error)",
			},
		},
		{
			name:   "payment",
			target: reflect.TypeFor[paymentability.Ability](),
			signatures: []string{
				"CollectMoney(context.Context, *paymenttype.CollectMoneyParams) (*paymenttype.TenPayResult, error)",
				"GeneratePayQCode(context.Context) (*paymenttype.QRCodeResult, error)",
				"GetBankCardList(context.Context) (*paymenttype.TenPayResult, error)",
				"GrabHongBao(context.Context, *paymenttype.GrabHongBaoParams) (*paymenttype.HongBaoResult, error)",
				"QueryHongBaoDetail(context.Context, *paymenttype.QueryHongBaoDetailParams) (*paymenttype.HongBaoResult, error)",
				"QueryHongBaoList(context.Context, *paymenttype.QueryHongBaoListParams) (*paymenttype.HongBaoResult, error)",
			},
		},
		{
			name:   "user",
			target: reflect.TypeFor[userability.Ability](),
			signatures: []string{
				"DelSafeDevice(context.Context, string) (*usertype.DeleteSafeDeviceResult, error)",
				"GetProfile(context.Context) (*usertype.ProfileResult, error)",
				"GetQRCode(context.Context, uint32) (*usertype.QRCodeResult, error)",
				"GetSafetyInfo(context.Context) (*usertype.SafetyInfoResult, error)",
				"ReportMotion(context.Context, string, string, int64) (*usertype.MotionResult, error)",
				"SetAlias(context.Context, string) (*usertype.SetResult, error)",
				"SetPrivacy(context.Context, int32, int32) (*usertype.OperateResult, error)",
				"UpdateProfile(context.Context, *usertype.UpdateProfileParams) (*usertype.OperateResult, error)",
				"UploadAvatar(context.Context, []uint8) (*usertype.UploadAvatarResult, error)",
			},
		},
	}
	for _, contract := range contracts {
		test.Run(contract.name, func(test *testing.T) {
			actual := methodSignatures(contract.target)
			if !slices.Equal(actual, contract.signatures) {
				test.Fatalf("%s 公开方法签名与已核对能力不一致：\n实际：%v\n预期：%v", contract.name, actual, contract.signatures)
			}
		})
	}
}
