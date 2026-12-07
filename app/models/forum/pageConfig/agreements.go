package pageConfig

import (
	"strings"

	"github.com/leancodebox/GooseForum/app/bundles/jsonopt"
)

const RegistrationAgreements = "registrationAgreements"

type AgreementsConfig map[string]AgreementPair

type Agreement struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}
type AgreementPair struct {
	Terms   Agreement `json:"terms"`
	Privacy Agreement `json:"privacy"`
}

var agreementTemplates = map[string]AgreementPair{
	"zh": {Terms: Agreement{"服务条款", "请妥善保管账号，尊重其他成员，仅发布有权分享的内容。管理员可依据社区规则处理内容或限制账号。对处理结果有疑问，请联系站点管理员。"}, Privacy: Agreement{"隐私政策", "本站使用注册资料和登录信息来管理账号、验证身份和维护安全。公开发表的主题、回复和公开个人资料可被访客阅读。如需更正或删除个人信息，请联系站点管理员。"}},
	"en": {Terms: Agreement{"Terms of service", "Keep your account secure, respect other members and share only content you have the right to publish. Moderators may remove content or restrict accounts under the community rules. Contact the site administrator to ask about a decision."}, Privacy: Agreement{"Privacy policy", "The site uses registration and login information to manage accounts, verify identity and protect the community. Visitors can read public profiles, topics and replies. Contact the site administrator to request corrections or deletion of personal information."}},
	"ja": {Terms: Agreement{"利用規約", "アカウントを安全に管理し、他の利用者を尊重してください。投稿は公開する権利のある内容に限ります。管理者はルールに基づき投稿や利用を制限できます。"}, Privacy: Agreement{"プライバシーポリシー", "登録情報とログイン情報はアカウント管理、本人確認、安全のために利用します。公開プロフィールと投稿は誰でも閲覧できます。訂正や削除は管理者にご連絡ください。"}},
	"fr": {Terms: Agreement{"Conditions d’utilisation", "Protégez votre compte, respectez les autres membres et publiez uniquement des contenus que vous avez le droit de partager. La modération peut retirer des publications ou restreindre un compte selon les règles du forum."}, Privacy: Agreement{"Politique de confidentialité", "Les données d’inscription et de connexion servent à gérer et sécuriser les comptes. Les visiteurs peuvent lire les profils et messages publics. Contactez l’administration pour faire rectifier ou supprimer vos données."}},
	"it": {Terms: Agreement{"Termini di servizio", "Proteggi il tuo account, rispetta gli altri membri e pubblica solo contenuti che hai il diritto di condividere. I moderatori possono rimuovere contenuti o limitare gli account secondo le regole del forum."}, Privacy: Agreement{"Informativa sulla privacy", "I dati di registrazione e accesso servono a gestire e proteggere gli account. I visitatori possono leggere i profili e i messaggi pubblici. Contatta gli amministratori per correggere o cancellare i tuoi dati."}},
	"ko": {Terms: Agreement{"이용약관", "계정을 안전하게 관리하고 다른 회원을 존중하며 공유할 권리가 있는 내용만 게시하세요. 운영자는 커뮤니티 규칙에 따라 게시물을 삭제하거나 계정을 제한할 수 있습니다."}, Privacy: Agreement{"개인정보 처리방침", "가입 및 로그인 정보는 계정 관리, 본인 확인과 보안에 사용됩니다. 공개 프로필과 게시글은 방문자가 읽을 수 있습니다. 개인정보 수정이나 삭제는 운영자에게 요청하세요."}},
	"ru": {Terms: Agreement{"Условия использования", "Берегите свой аккаунт, уважайте других участников и публикуйте только материалы, которыми вправе делиться. Модераторы могут удалять публикации или ограничивать аккаунты согласно правилам форума."}, Privacy: Agreement{"Политика конфиденциальности", "Данные регистрации и входа используются для управления аккаунтами, проверки личности и безопасности. Посетители могут читать открытые профили и сообщения. Для исправления или удаления данных обратитесь к администратору."}},
}

func (s AgreementsConfig) AgreementFor(kind, locale, defaultLocale string) (Agreement, string) {
	for _, lang := range []string{locale, defaultLocale, "zh"} {
		pair, ok := s[lang]
		if !ok {
			pair = agreementTemplates[lang]
		}
		doc := pair.Terms
		if kind == "privacy" {
			doc = pair.Privacy
		}
		if strings.TrimSpace(doc.Body) != "" {
			return doc, lang
		}
	}
	pair := agreementTemplates["zh"]
	if kind == "privacy" {
		return pair.Privacy, "zh"
	}
	return pair.Terms, "zh"
}
func (s AgreementsConfig) EditableAgreements() map[string]AgreementPair {
	docs := make(map[string]AgreementPair, len(agreementTemplates))
	for lang, pair := range agreementTemplates {
		if saved, ok := s[lang]; ok {
			pair = saved
		}
		docs[lang] = pair
	}
	return docs
}

func SaveAgreement(locale, kind string, doc Agreement) error {
	return updateConfig(RegistrationAgreements, func(row Entity) (string, error) {
		var config AgreementsConfig
		if row.Id != 0 {
			var err error
			config, err = jsonopt.DecodeE[AgreementsConfig](row.Config)
			if err != nil {
				return "", err
			}
		}
		if config == nil {
			config = AgreementsConfig{}
		}
		pair, ok := config[locale]
		if !ok {
			pair = agreementTemplates[locale]
		}
		if kind == "terms" {
			pair.Terms = doc
		} else {
			pair.Privacy = doc
		}
		config[locale] = pair
		return jsonopt.Encode(config), nil
	})
}
