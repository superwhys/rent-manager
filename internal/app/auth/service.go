package auth

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/miebyte/authkit"

	appcore "github.com/superwhys/rent-manager/internal/app"
)

type AccountProfileRepository interface {
	UpdateUsername(context.Context, string, string) error
}

// Service 只在注册用例中允许 authkit 新建账号。
type Service struct {
	*authkit.Service
	store    authkit.Store
	profiles AccountProfileRepository
}

func NewService(
	store authkit.Store,
	profiles AccountProfileRepository,
	sender authkit.CodeSender,
	config authkit.Config,
) (*Service, error) {
	if profiles == nil {
		return nil, errors.New("账号资料仓储未配置")
	}
	service, err := authkit.NewService(store, sender, nil, nil, config)
	if err != nil {
		return nil, err
	}
	return &Service{Service: service, store: store, profiles: profiles}, nil
}

// UpdateAccount 只修改当前登录账号的展示名称，保留登录凭证与会话。
func (s *Service) UpdateAccount(ctx context.Context, input UpdateAccountRequest) (*authkit.Account, error) {
	accountID, err := appcore.AccountIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	if !utf8.ValidString(input.Username) || strings.ContainsFunc(input.Username, unicode.IsControl) {
		return nil, authkit.ErrInvalidInput
	}
	username := strings.TrimSpace(input.Username)
	if username == "" || utf8.RuneCountInString(username) > 64 {
		return nil, authkit.ErrInvalidInput
	}
	if err := s.profiles.UpdateUsername(ctx, accountID, username); err != nil {
		return nil, err
	}
	return s.store.Accounts().GetByID(ctx, accountID)
}

// Register 原子地验证邮箱、创建账号、设置密码并签发有效会话。
func (s *Service) Register(
	ctx context.Context,
	input RegisterRequest,
	ip string,
) (*authkit.LoginResult, error) {
	return s.verifyAndSetPassword(ctx, input, ip, true)
}

// ResetPassword 只允许已注册邮箱凭新验证码更换密码，authkit 同时撤销旧会话。
func (s *Service) ResetPassword(
	ctx context.Context,
	input RegisterRequest,
	ip string,
) (*authkit.LoginResult, error) {
	return s.verifyAndSetPassword(ctx, input, ip, false)
}

func (s *Service) verifyAndSetPassword(
	ctx context.Context,
	input RegisterRequest,
	ip string,
	register bool,
) (*authkit.LoginResult, error) {
	length := utf8.RuneCountInString(input.Password)
	if !utf8.ValidString(input.Password) || length < 8 || length > 128 || len(ip) > 512 {
		return nil, authkit.ErrInvalidInput
	}
	var outcome authkit.Outcome
	err := s.store.WithTransaction(ctx, func(repos authkit.Repositories) error {
		var policy authkit.RegistrationPolicy
		if register {
			policy = authkit.RegistrationPolicyFunc(
				func(context.Context, authkit.Registration) error { return nil },
			)
		}
		tx := s.InTransaction(repos, policy)
		var err error
		outcome, err = tx.LoginEmail(
			ctx,
			authkit.EmailLoginInput{Email: input.Email, Code: input.Code},
		)
		// 验证拒绝必须提交，保留验证码的错误尝试次数。
		if err != nil || outcome.Rejected != nil {
			return err
		}
		if outcome.Login.Created != register {
			return authkit.ErrConflict
		}
		identifier := ""
		if register {
			identifier = outcome.Login.Account.Email
		}
		if err := tx.SetPassword(ctx, authkit.SetPasswordInput{
			AccountID:  outcome.Login.Account.ID,
			Identifier: identifier,
			Password:   input.Password,
		}); err != nil {
			return err
		}
		// 设置密码会撤销已有会话，之后才签发交付给客户端的会话。
		outcome, err = tx.LoginPassword(ctx, authkit.PasswordLoginInput{
			Identifier: outcome.Login.Account.Email, Password: input.Password, IP: ip,
		})
		if outcome.Rejected != nil {
			return outcome.Rejected
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if outcome.Rejected != nil {
		return nil, outcome.Rejected
	}
	outcome.Login.Created = register
	return outcome.Login, nil
}
