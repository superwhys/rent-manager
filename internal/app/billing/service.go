package billing

import (
	"context"
	"errors"
	"time"

	"github.com/superwhys/rent-manager/internal/app"
	"github.com/superwhys/rent-manager/internal/domain/rbac"
	"github.com/superwhys/rent-manager/internal/domain/rentbill"
	"github.com/superwhys/rent-manager/internal/domain/room"
	"github.com/superwhys/rent-manager/internal/domain/tenant"
	"github.com/superwhys/rent-manager/internal/domain/unit"
)

type Service struct {
	books       rentbill.BookRepository
	bills       rentbill.Repository
	rooms       room.Repository
	units       unit.Repository
	permissions rbac.IRbacService
	now         func() time.Time
}

var shanghai = time.FixedZone("Asia/Shanghai", 8*60*60)

func NewService(
	books rentbill.BookRepository,
	bills rentbill.Repository,
	rooms room.Repository,
	units unit.Repository,
	permissions rbac.Repository,
) *Service {
	return &Service{
		books:       books,
		bills:       bills,
		rooms:       rooms,
		units:       units,
		permissions: rbac.NewRbacService(permissions),
		now:         time.Now,
	}
}

func (s *Service) today() string { return s.now().In(shanghai).Format(time.DateOnly) }

type access struct {
	rentbill.Scope
	actor string
}

func (a access) owner() bool { return a.actor == a.Owner }

func (s *Service) access(ctx context.Context, uid int, codes ...string) (access, error) {
	id, err := app.AccountIDFromContext(ctx)
	if err != nil {
		return access{}, err
	}
	u, err := s.units.GetByID(ctx, uid)
	if err != nil {
		return access{}, err
	}
	a := access{Scope: rentbill.Scope{UnitID: uid, Owner: u.AccountID}, actor: id}
	if !a.owner() {
		for _, code := range codes {
			if err := s.permissions.RequireUnitPermission(ctx, id, uid, code); err != nil {
				return access{}, err
			}
		}
	}
	return a, nil
}

func (s *Service) allowed(ctx context.Context, a access, code string) (bool, error) {
	if a.owner() {
		return true, nil
	}
	err := s.permissions.RequireUnitPermission(ctx, a.actor, a.UnitID, code)
	if errors.Is(err, rbac.ErrForbidden) || errors.Is(err, rbac.ErrUnitNotInAccount) {
		return false, nil
	}
	return err == nil, err
}

func (s *Service) roomAccess(ctx context.Context, id int, codes ...string) (access, error) {
	r, err := s.rooms.GetByID(ctx, id)
	if err != nil {
		return access{}, err
	}
	a, err := s.access(ctx, r.UnitID, codes...)
	a.RoomID = r.ID
	return a, err
}

func (s *Service) book(ctx context.Context, a access, tenantID int) (*rentbill.Book, error) {
	if tenantID < 1 {
		return nil, tenant.ErrNotFound
	}
	a.TenantID = tenantID
	list, err := s.books.List(ctx, a.Scope)
	if err != nil {
		return nil, err
	}
	if len(list) != 1 {
		return nil, tenant.ErrNotFound
	}
	return list[0], nil
}

func (s *Service) change(
	ctx context.Context,
	a access,
	action, requestID string,
	body any,
	f func(*rentbill.Book) error,
) (rentbill.Result, error) {
	return s.books.Change(
		ctx,
		rentbill.Mutation{
			Scope:     a.Scope,
			ActorID:   a.actor,
			Action:    action,
			RequestID: requestID,
			Digest:    rentbill.Digest([]any{a.Scope, body}),
		},
		f,
	)
}

func dateRange(month, from, to string) (string, string, error) {
	if month != "" {
		start, err := time.Parse("2006-01", month)
		if err != nil || start.Year() < 1 {
			return "", "", rentbill.ErrInvalidPeriodMonth
		}
		if from == "" {
			from = start.Format(time.DateOnly)
		}
		if to == "" {
			to = start.AddDate(0, 1, -1).Format(time.DateOnly)
		}
	}
	for _, day := range []string{from, to} {
		if day != "" {
			if d, err := time.Parse(time.DateOnly, day); err != nil || d.Year() < 1 {
				return "", "", rentbill.ErrInvalidDueDate
			}
		}
	}
	if to != "" && from > to {
		return "", "", rentbill.ErrInvalidDueDate
	}
	return from, to, nil
}

func includes(date, from, to string) bool {
	return (from == "" || date >= from) && (to == "" || date <= to)
}

func needsReview(b *rentbill.Book) bool {
	for _, r := range b.Reviews {
		if r.ResolvedAt == nil {
			return true
		}
	}
	return false
}
