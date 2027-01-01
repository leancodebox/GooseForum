package api

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/leancodebox/GooseForum/app/bundles/algorithm"
	"github.com/leancodebox/GooseForum/app/bundles/captchaOpt"
	"github.com/leancodebox/GooseForum/app/bundles/i18n"
	"github.com/leancodebox/GooseForum/app/http/controllers/component"
	"github.com/leancodebox/GooseForum/app/models/filemodel/filedata"
	"github.com/leancodebox/GooseForum/app/models/forum/userFollow"
	"github.com/leancodebox/GooseForum/app/models/forum/users"
	"github.com/leancodebox/GooseForum/app/models/hotdataserve"
	"github.com/leancodebox/GooseForum/app/service/authsessionservice"
	"github.com/leancodebox/GooseForum/app/service/emailactivationservice"
	"github.com/leancodebox/GooseForum/app/service/filestorage"
	"github.com/leancodebox/GooseForum/app/service/fileusageservice"
	"github.com/leancodebox/GooseForum/app/service/mailservice"
	"github.com/leancodebox/GooseForum/app/service/mfaservice"
	"github.com/leancodebox/GooseForum/app/service/registrationservice"
	"github.com/leancodebox/GooseForum/app/service/tokenservice"
	"github.com/leancodebox/GooseForum/app/service/trustlevelservice"
	"github.com/leancodebox/GooseForum/app/service/urlconfig"
	"github.com/leancodebox/GooseForum/app/service/usersearchservice"
	"github.com/leancodebox/GooseForum/app/service/userservice"
)

func GetCaptcha(req component.BetterRequest[component.Null]) component.Response {
	captchaId, captchaImg := captchaOpt.GenerateCaptcha()
	if captchaId == "" {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	return component.SuccessResponse(map[string]any{
		"captchaId":  captchaId,
		"captchaImg": captchaImg,
	})
}

type GetUserCardReq struct {
	UserId uint64 `form:"userId" query:"userId" json:"userId" binding:"required"`
}

func GetUserCard(req component.BetterRequest[GetUserCardReq]) component.Response {
	userId := req.Params.UserId
	card, ok := userservice.GetUserCard(userId)
	if !ok {
		return component.FailResponseCode(component.MessageUserNotFound, nil)
	}
	currentUserId := req.UserId
	card.IsSelf = currentUserId == userId
	card.IsFollowing = false
	if currentUserId > 0 && currentUserId != userId {
		card.IsFollowing = userFollow.IsFollowing(currentUserId, userId)
	}

	return component.SuccessResponse(card)
}

type EditUserEmailReq struct {
	Email   string `json:"email" validate:"required,email"`
	MFACode string `json:"mfaCode"`
}

var sendEmailChangeVerification = emailactivationservice.SendActivationEmailNow

// EditUserEmail updates the current user's email and resets activation state.
func EditUserEmail(req component.BetterRequest[EditUserEmailReq]) component.Response {
	userEntity, err := req.GetUser()
	if err != nil {
		return component.FailResponseCode(component.MessageUserFetchFailed, nil)
	}

	newEmail := strings.TrimSpace(req.Params.Email)

	if err := component.ValidateEmailDomain(newEmail); err != nil {
		return component.FailResponseError(err)
	}

	if users.ExistEmail(newEmail) {
		return component.FailResponseCode(component.MessageAuthEmailExists, nil)
	}
	if err := mailservice.CheckConfigured(); err != nil {
		return component.FailResponseCode(component.MessageAuthActivationResendFailed, nil)
	}
	if err := mfaservice.VerifySecondFactor(req.Ctx, userEntity.Id, req.Params.MFACode); err != nil {
		return component.FailResponseCode(mfaErrorCode(err), nil)
	}
	prospective := userEntity
	prospective.Email = newEmail
	prospective.IsActivated = users.ActivationPending
	prospective.ActivatedAt = nil
	prospective.RequiresEmailVerification = true
	if err := sendEmailChangeVerification(&prospective); err != nil {
		slog.Info("验证邮件发送失败", "userId", userEntity.Id, "error", err)
		return component.FailResponseCode(component.MessageAuthActivationResendFailed, nil)
	}
	err = users.UpdateEmailByVersion(userEntity.Id, userEntity.TokenVersion, newEmail)
	if errors.Is(err, users.ErrEmailExists) {
		return component.FailResponseCode(component.MessageAuthEmailExists, nil)
	}
	if err != nil {
		return component.FailResponseCode(component.MessageUserUpdateFailed, nil)
	}
	userEntity, err = users.Get(userEntity.Id)
	if err != nil {
		return component.FailResponseCode(component.MessageUserFetchFailed, nil)
	}
	userservice.RefreshUserCaches(&userEntity)
	authsessionservice.LogSecurityEvent(req.Ctx, userEntity.Id, "email_change")
	authsessionservice.ClearCookie(req.Ctx)

	return component.SuccessResponseCode("更新成功", component.MessageUserUpdateSuccess, nil)
}

func ResendActivationEmail(req component.BetterRequest[component.Null]) component.Response {
	userEntity, err := req.GetUser()
	if err != nil || userEntity.Id == 0 {
		return component.FailResponseCode(component.MessageUserFetchFailed, nil)
	}

	if err := registrationservice.AllowMail(req.Ctx.IP(), userEntity.Email); err != nil {
		return component.FailResponseCode(component.MessageRegistrationRateLimited, nil)
	}
	result, err := emailactivationservice.Resend(userEntity)
	if err != nil {
		if errors.Is(err, emailactivationservice.ErrDisabled) {
			return component.FailResponseCode(component.MessageAuthActivationDisabled, nil)
		}
		if errors.Is(err, emailactivationservice.ErrAlreadyVerified) {
			return component.FailResponseCode(component.MessageAuthActivationAlreadyVerified, nil)
		}
		if errors.Is(err, emailactivationservice.ErrCooldown) {
			return component.FailResponseCode(component.MessageAuthActivationResendCooldown, component.MessageParams{
				"retryAfterSeconds": result.RetryAfterSeconds,
			})
		}
		if errors.Is(err, emailactivationservice.ErrDailyLimit) {
			return component.FailResponseCode(component.MessageAuthActivationResendDaily, component.MessageParams{
				"limit": result.DailyLimit,
			})
		}
		slog.Error("resend activation email failed", "userId", userEntity.Id, "err", err)
		return component.FailResponseCode(component.MessageAuthActivationResendFailed, nil)
	}

	return component.SuccessResponseCode(map[string]any{
		"remainingToday": result.RemainingToday,
	}, component.MessageAuthActivationResendSuccess, component.MessageParams{
		"remainingToday": result.RemainingToday,
	})
}

type EditUsernameReq struct {
	Username string `json:"username" validate:"required"`
}

// EditUsername updates the current user's username.
func EditUsername(req component.BetterRequest[EditUsernameReq]) component.Response {
	userEntity, err := req.GetUser()
	if err != nil {
		return component.FailResponseCode(component.MessageUserFetchFailed, nil)
	}
	newUsername := strings.TrimSpace(req.Params.Username)
	if !component.ValidateUsername(newUsername) {
		return component.FailResponseCode(component.MessageAuthUsernameInvalid, nil)
	}
	if users.ExistUsername(newUsername) {
		return component.FailResponseCode(component.MessageAuthUsernameExists, nil)
	}
	err = users.UpdateUsernameByVersion(userEntity.Id, userEntity.TokenVersion, newUsername)
	if errors.Is(err, users.ErrUsernameExists) {
		return component.FailResponseCode(component.MessageAuthUsernameExists, nil)
	}
	if err != nil {
		return component.FailResponseCode(component.MessageUserUpdateFailed, nil)
	}
	usersearchservice.Sync(userEntity.Id)
	if current, err := users.Get(userEntity.Id); err == nil {
		userservice.RefreshUserCaches(&current)
	}

	return component.SuccessResponseCode("更新成功", component.MessageUserUpdateSuccess, nil)
}

type EditUserInfoReq struct {
	Nickname            string                    `json:"nickname"`
	Bio                 string                    `json:"bio"`
	Signature           string                    `json:"signature"`
	Website             string                    `json:"website"`
	WebsiteName         string                    `json:"websiteName"`
	Locale              string                    `json:"locale,omitempty"`
	ExternalInformation users.ExternalInformation `json:"externalInformation"`
}

// EditUserInfo updates the current user's profile fields.
func EditUserInfo(req component.BetterRequest[EditUserInfoReq]) component.Response {
	userEntity, err := req.GetUser()
	if err != nil {
		return component.FailResponseCode(component.MessageUserFetchFailed, nil)
	}

	nicknameChanged := userEntity.Nickname != req.Params.Nickname
	userEntity.Nickname = req.Params.Nickname
	if req.Params.Bio != "" {
		userEntity.Bio = req.Params.Bio
	}
	if req.Params.Signature != "" {
		userEntity.Signature = req.Params.Signature
	}
	userEntity.Website = req.Params.Website
	userEntity.WebsiteName = req.Params.WebsiteName
	if strings.TrimSpace(req.Params.Locale) != "" {
		userEntity.Locale = i18n.Normalize(req.Params.Locale)
	}
	userEntity.ExternalInformation = req.Params.ExternalInformation

	err = userservice.SaveUser(&userEntity)
	if err != nil {
		return component.FailResponseCode(component.MessageUserUpdateFailed, nil)
	}
	if nicknameChanged {
		usersearchservice.Sync(userEntity.Id)
	}
	return component.SuccessResponseCode("更新成功", component.MessageUserUpdateSuccess, nil)
}

type EditUserProfileCoverReq struct {
	ProfileCoverUrl string `json:"profileCoverUrl"`
}

// EditUserProfileCover updates the current user's profile cover.
func EditUserProfileCover(req component.BetterRequest[EditUserProfileCoverReq]) component.Response {
	userEntity, err := req.GetUser()
	if err != nil {
		return component.FailResponseCode(component.MessageUserFetchFailed, nil)
	}
	cover := strings.TrimSpace(req.Params.ProfileCoverUrl)
	if cover != "" && cover != userEntity.ProfileCoverUrl {
		policy, err := trustlevelservice.ResolvePolicy(userEntity.Id)
		if err != nil {
			return component.FailResponseCode(component.MessageUserUpdateFailed, nil)
		}
		if !policy.Limits.AllowProfileCover {
			return component.FailResponseCode(component.MessagePermissionDenied, nil)
		}
	}

	userEntity.ProfileCoverUrl = cover
	err = userservice.SaveUser(&userEntity)
	if err != nil {
		return component.FailResponseCode(component.MessageUserUpdateFailed, nil)
	}
	return component.SuccessResponseCode("更新成功", component.MessageUserUpdateSuccess, nil)
}

type SetPresetAvatarReq struct {
	AvatarUrl string `json:"avatarUrl" validate:"required"`
}

// SetPresetAvatar switches the current user to an enabled preset.
func SetPresetAvatar(req component.BetterRequest[SetPresetAvatarReq]) component.Response {
	userEntity, err := req.GetUser()
	if err != nil {
		return component.FailResponseCode(component.MessageUserFetchFailed, nil)
	}

	avatarUrl := strings.TrimSpace(req.Params.AvatarUrl)
	if !slices.Contains(hotdataserve.GetSiteSettingsConfigCache().EnabledAvatarFiles(), avatarUrl) {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}

	userEntity.AvatarUrl = avatarUrl
	if err := userservice.SaveUser(&userEntity); err != nil {
		return component.FailResponseCode(component.MessageUserUpdateFailed, nil)
	}
	return component.SuccessResponse(map[string]string{
		"avatarUrl": userEntity.GetWebAvatarUrl(),
	})
}

type WearBadgeReq struct {
	BadgeCode string `json:"badgeCode"`
}

func WearBadge(req component.BetterRequest[WearBadgeReq]) component.Response {
	badgeCode := strings.TrimSpace(req.Params.BadgeCode)
	if !userservice.SetWornBadge(req.UserId, badgeCode) {
		return component.FailResponseCode(component.MessageRequestInvalidParams, nil)
	}
	return component.SuccessResponseCode("更新成功", component.MessageUserUpdateSuccess, nil)
}

// UploadAvatar stores a new avatar for the current user.
func UploadAvatar(c fiber.Ctx) {
	postingConfig := hotdataserve.GetPostingSettingsConfigCache()
	if !postingConfig.UploadControl.AllowAttachments {
		c.Status(200).JSON(component.FailDataCode(component.MessageUploadAttachmentDisabled, nil))
		return
	}

	userId := fiber.Locals[uint64](c, "userId")

	if userId == 0 {
		c.Status(200).JSON(component.FailDataCode(component.MessageAuthRequired, nil))
		return
	}

	userEntity, err := users.Get(userId)
	if err != nil {
		c.Status(200).JSON(component.FailDataCode(component.MessageUserFetchFailed, nil))
		return
	}

	if code, err := component.CheckUserPermission(&userEntity, component.PermissionActionUploadAttachment); err != nil {
		c.Status(code).JSON(component.FailDataError(err))
		return
	}

	uploadPolicy, err := trustlevelservice.ResolvePolicy(userId)
	if err == nil {
		err = uploadPolicy.ValidateUpload(0, true)
	}
	if err != nil {
		writeAvatarPolicyError(c, err)
		return
	}

	files, err := avatarFormFiles(c)
	if err != nil {
		slog.Error(err.Error())
		c.Status(200).JSON(component.FailDataCode(component.MessageUploadFileMissing, nil))
		return
	}

	fileCount := files.Count()
	if err := uploadPolicy.ValidateUpload(fileCount, true); err != nil {
		writeAvatarPolicyError(c, err)
		return
	}

	maxSize := avatarUploadMaxSize()
	if configMaxSize := int64(postingConfig.UploadControl.MaxAttachmentSizeKb) * 1024; configMaxSize > 0 && configMaxSize < maxSize {
		maxSize = configMaxSize
	}
	allowedExts := postingConfig.UploadControl.AuthorizedExtensions

	mainData, err := readAvatarUploadFile(files.Main, maxSize, allowedExts)
	if err != nil {
		c.Status(200).JSON(component.FailDataError(err))
		return
	}

	var fileEntities []*filestorage.Metadata
	if files.AvatarMedium == nil {
		fileEntity, err := filestorage.SaveAvatar(c.Context(), userId, mainData, files.Main.Filename)
		if err != nil {
			c.Status(200).JSON(component.FailDataCode(
				component.MessageUploadSaveFailed,

				component.MessageParams{"error": err.Error()}))
			return
		}
		fileEntities = []*filestorage.Metadata{fileEntity}
	} else {
		uploads := make([]filestorage.AvatarUpload, 0, 2)
		uploads = append(uploads, filestorage.AvatarUpload{
			Filename: files.Main.Filename,
			Data:     mainData,
		})
		fileData, err := readAvatarUploadFile(files.AvatarMedium, maxSize, allowedExts)
		if err != nil {
			c.Status(200).JSON(component.FailDataError(err))
			return
		}
		uploads = append(uploads, filestorage.AvatarUpload{
			Filename: files.AvatarMedium.Filename,
			Data:     fileData,
		})

		fileEntities, err = filestorage.SaveAvatarSet(c.Context(), userId, uploads)
		if err != nil {
			c.Status(200).JSON(component.FailDataCode(
				component.MessageUploadSaveFailed,

				component.MessageParams{"error": err.Error()}))
			return
		}
	}

	userEntity.AvatarUrl = fileEntities[0].Name
	if err := userservice.SaveUser(&userEntity); err != nil {
		c.Status(200).JSON(component.FailDataCode(component.MessageUserUpdateFailed, nil))
		return
	}

	fileNames := make([]string, 0, len(fileEntities))
	for _, fileEntity := range fileEntities {
		if fileEntity != nil {
			fileNames = append(fileNames, fileEntity.Name)
		}
	}
	fileusageservice.ReplaceAvatar(userId, fileNames)

	response := map[string]string{
		"avatarUrl": urlconfig.FilePath(fileEntities[0].Name),
	}
	if len(fileEntities) > 1 {
		response["avatarMediumUrl"] = urlconfig.FilePath(fileEntities[1].Name)
	}
	c.Status(200).JSON(component.SuccessDataCode(response, component.MessageUploadSuccess, nil))
}

type avatarUploadFiles struct {
	Main         *multipart.FileHeader
	AvatarMedium *multipart.FileHeader
}

func (files avatarUploadFiles) Count() int {
	count := 0
	for _, file := range []*multipart.FileHeader{files.Main, files.AvatarMedium} {
		if file != nil {
			count++
		}
	}
	return count
}

func avatarFormFiles(c fiber.Ctx) (avatarUploadFiles, error) {
	main, err := c.FormFile("avatar")
	if err != nil {
		return avatarUploadFiles{}, err
	}

	files := avatarUploadFiles{Main: main}
	files.AvatarMedium, _ = c.FormFile("avatarMedium")
	return files, nil
}

func avatarUploadMaxSize() int64 {
	return int64(filestorage.MaxFileSize)
}

func readAvatarUploadFile(file *multipart.FileHeader, maxSize int64, allowedExts []string) ([]byte, error) {
	if file.Filename == "" {
		return nil, component.NewMessageError(component.MessageUploadFilenameRequired, "文件名不能为空", nil)
	}
	if file.Size > maxSize {
		return nil, component.NewMessageError(
			component.MessageUploadFileTooLarge,
			fmt.Sprintf("文件大小超过限制，最大允许%dKB", maxSize/1024),
			component.MessageParams{"maxSizeKb": maxSize / 1024},
		)
	}

	ext := strings.ToLower(filepath.Ext(file.Filename))
	if len(allowedExts) > 0 {
		if !isAllowedExtension(ext, allowedExts) {
			extensions := strings.Join(allowedExts, ", ")
			return nil, component.NewMessageError(
				component.MessageUploadUnsupportedExt,
				"不支持的文件格式，允许的格式为: "+extensions,
				component.MessageParams{"extensions": extensions},
			)
		}
	}
	contentType, err := filedata.CheckImageType(file.Filename)
	if err != nil {
		return nil, component.NewMessageError(component.MessageUploadUnsupportedImage, "不支持的图片格式，仅支持 JPG、PNG、GIF、WebP、BMP 格式", nil)
	}

	src, err := file.Open()
	if err != nil {
		return nil, component.NewMessageError(component.MessageUploadOpenFailed, "打开文件失败", nil)
	}
	defer func() { _ = src.Close() }()

	header := make([]byte, 512)
	n, _ := io.ReadFull(src, header)

	remainingData, err := io.ReadAll(io.LimitReader(src, maxSize-int64(n)+1))
	if err != nil {
		return nil, component.NewMessageError(component.MessageUploadReadFailed, "读取文件失败", nil)
	}
	fileData := append(bytes.Clone(header[:n]), remainingData...)
	if int64(len(fileData)) > maxSize {
		return nil, component.NewMessageError(
			component.MessageUploadFileTooLarge,
			fmt.Sprintf("文件大小超过限制，最大允许%dKB", maxSize/1024),
			component.MessageParams{"maxSizeKb": maxSize / 1024},
		)
	}
	if err := validateUploadedImage(bytes.NewReader(fileData), contentType); err != nil {
		return nil, component.NewMessageError(component.MessageUploadInvalidImage, "文件内容不是有效的图片格式", nil)
	}
	return fileData, nil
}

// ChangePasswordReq is the password change request.
type ChangePasswordReq struct {
	MFACode     string `json:"mfaCode"`
	OldPassword string `json:"oldPassword" validate:"required"`
	NewPassword string `json:"newPassword" validate:"required"`
}

// ChangePassword updates the current user's password.
func ChangePassword(req component.BetterRequest[ChangePasswordReq]) component.Response {
	userEntity, err := req.GetUser()
	if err != nil {
		return component.FailResponseCode(component.MessageUserFetchFailed, nil)
	}
	if err = component.ValidatePassword(req.Params.NewPassword, 6); err != nil {
		return component.FailResponseError(err)
	}
	err = algorithm.VerifyEncryptPassword(userEntity.Password, req.Params.OldPassword)
	if err != nil {
		return component.FailResponseCode(component.MessageAuthOldPasswordInvalid, nil)
	}
	if err = mfaservice.VerifySecondFactor(req.Ctx, userEntity.Id, req.Params.MFACode); err != nil {
		return component.FailResponseCode(mfaErrorCode(err), nil)
	}

	newHash, err := algorithm.MakePassword(req.Params.NewPassword)
	if err != nil {
		return component.FailResponseCode(component.MessageAuthPasswordUpdateFailed, nil)
	}
	updated, err := users.UpdatePasswordByVersion(userEntity.Id, userEntity.TokenVersion, newHash)
	if err != nil || !updated {
		return component.FailResponseCode(component.MessageAuthPasswordUpdateFailed, nil)
	}
	authsessionservice.LogPasswordChange(req.Ctx, userEntity.Id)
	if refreshed, getErr := users.Get(userEntity.Id); getErr == nil {
		userservice.RefreshUserCaches(&refreshed)
	}
	authsessionservice.ClearCookie(req.Ctx)

	return component.SuccessResponseCode("密码修改成功", component.MessageAuthPasswordUpdateSuccess, nil)
}

// ForgotPasswordReq is the password reset email request.
type ForgotPasswordReq struct {
	Email        string `json:"email" validate:"required,email"`
	CaptchaId    string `json:"captchaId"`
	CaptchaCode  string `json:"captchaCode"`
	CaptchaToken string `json:"captchaToken"`
}

// ForgotPassword 忘记密码 - 发送重置邮件
func ForgotPassword(req component.BetterRequest[ForgotPasswordReq]) component.Response {
	security, err := hotdataserve.LoadSecuritySettings()
	if err != nil {
		return component.FailResponseCode(component.MessageOperationFailed, nil)
	}
	if !validAuthCaptcha(req.Ctx, security.RegistrationCaptcha, "forgot", req.Params.CaptchaId, req.Params.CaptchaCode, req.Params.CaptchaToken) {
		return component.FailResponseCode(component.MessageAuthCaptchaInvalid, nil)
	}
	if err := registrationservice.AllowMail(req.Ctx.IP(), req.Params.Email); err != nil {
		return component.FailResponseCode(component.MessageRegistrationRateLimited, nil)
	}

	userEntity, err := users.GetByEmail(req.Params.Email)
	if err != nil {
		// 为了安全考虑，即使邮箱不存在也返回成功消息
		return component.SuccessResponseCode("操作成功：如果该邮箱已注册，您将收到密码重置邮件", component.MessageAuthResetMailQueued, nil)
	}

	token, err := tokenservice.GeneratePasswordResetToken(userEntity.Id, userEntity.Email, userEntity.TokenVersion)
	if err != nil {
		return component.FailResponseCode(component.MessageAuthResetTokenCreateFailed, nil)
	}

	err = mailservice.AddToQueue(mailservice.EmailTask{
		To:       userEntity.Email,
		Username: userEntity.Username,
		Token:    token,
		Type:     mailservice.EmailTypePasswordReset,
		Locale:   userEntity.Locale,
	})
	if err != nil {
		slog.Error("添加密码重置邮件任务到队列失败", "error", err)
		return component.FailResponseCode(component.MessageAuthResetMailSendFailed, nil)
	}

	return component.SuccessResponseCode("操作成功：如果该邮箱已注册，您将收到密码重置邮件", component.MessageAuthResetMailQueued, nil)
}

// ResetPasswordReq is the password reset confirmation request.
type ResetPasswordReq struct {
	Token       string `json:"token" validate:"required"`
	NewPassword string `json:"newPassword" validate:"required"`
}

// ResetPassword 重置密码
func ResetPassword(req component.BetterRequest[ResetPasswordReq]) component.Response {
	claims, err := tokenservice.ParsePasswordResetToken(req.Params.Token)
	if err != nil {
		return component.FailResponseCode(component.MessageAuthResetTokenInvalid, nil)
	}

	userEntity, err := users.Get(claims.UserId)
	if err != nil {
		return component.FailResponseCode(component.MessageUserNotFound, nil)
	}

	if userEntity.Email != claims.Email || claims.TokenVersion == nil || userEntity.TokenVersion != *claims.TokenVersion {
		return component.FailResponseCode(component.MessageAuthResetTokenInvalid, nil)
	}

	if userEntity.EffectiveRestriction(time.Now()) == users.RestrictionBanned {
		return component.FailResponseCode(component.MessagePermissionUserFrozen, component.MessageParams{
			"action":     "写入",
			"actionCode": string(component.PermissionActionWrite),
		})
	}

	if err = component.ValidatePassword(req.Params.NewPassword, 6); err != nil {
		return component.FailResponseError(err)
	}

	newHash, err := algorithm.MakePassword(req.Params.NewPassword)
	if err != nil {
		return component.FailResponseCode(component.MessageAuthResetFailed, nil)
	}
	updated, err := users.UpdatePasswordByVersion(userEntity.Id, userEntity.TokenVersion, newHash)
	if err != nil || !updated {
		return component.FailResponseCode(component.MessageAuthResetFailed, nil)
	}
	authsessionservice.LogPasswordChange(req.Ctx, userEntity.Id)
	if refreshed, getErr := users.Get(userEntity.Id); getErr == nil {
		userservice.RefreshUserCaches(&refreshed)
	}

	return component.SuccessResponseCode("密码重置成功", component.MessageAuthResetSuccess, nil)
}

type EditUserPrivacyReq struct {
	ShowActivity  *bool `json:"showActivity"`
	ShowTopics    *bool `json:"showTopics" validate:"required"`
	ShowFollowing *bool `json:"showFollowing" validate:"required"`
}

func EditUserPrivacy(req component.BetterRequest[EditUserPrivacyReq]) component.Response {
	user, err := req.GetUser()
	if err != nil || user.Id == 0 {
		return component.FailResponseCode(component.MessageUserFetchFailed, nil)
	}
	if req.Params.ShowTopics == nil || req.Params.ShowFollowing == nil {
		return component.FailResponseCode(component.MessageUserUpdateFailed, nil)
	}
	if req.Params.ShowActivity != nil {
		user.HideActivity = !*req.Params.ShowActivity
	}
	user.HideTopics = !*req.Params.ShowTopics
	user.HideFollowing = !*req.Params.ShowFollowing
	if err := users.UpdatePrivacy(user.Id, user.HideTopics, user.HideFollowing, user.HideActivity); err != nil {
		return component.FailResponseCode(component.MessageUserUpdateFailed, nil)
	}
	userservice.RefreshUserCaches(&user)
	return component.SuccessResponseCode("更新成功", component.MessageUserUpdateSuccess, nil)
}

func writeAvatarPolicyError(c fiber.Ctx, err error) {
	var policy *trustlevelservice.PolicyError
	if errors.As(err, &policy) {
		c.Status(200).JSON(component.FailDataCode(component.MessageCode(policy.Code), component.MessageParams(policy.Params)))
		return
	}
	c.Status(500).JSON(component.FailDataCode(component.MessageOperationFailed, nil))
}
