package unit

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	appcore "github.com/superwhys/rent-manager/internal/app"
	domainrbac "github.com/superwhys/rent-manager/internal/domain/rbac"
	domainroom "github.com/superwhys/rent-manager/internal/domain/room"
	domainunit "github.com/superwhys/rent-manager/internal/domain/unit"
)

const (
	unitOccupancyStatusVacancy = "vacancy"
	unitOccupancyStatusFull    = "full"
)

var unitLocation = time.FixedZone("Asia/Shanghai", 8*60*60)

// Service 提供单元管理用例。
type cashRepository interface {
	MonthlyCash(context.Context, string, int, string) (int, error)
}

type Service struct {
	repo         domainunit.Repository
	roomRepo     domainroom.Repository
	rentBillRepo cashRepository
	rbacService  domainrbac.IRbacService
	now          func() time.Time
}

// NewService 创建单元管理服务。
func NewService(
	repo domainunit.Repository,
	roomRepo domainroom.Repository,
	rentBillRepo cashRepository,
	rbacRepo domainrbac.Repository,
) *Service {
	return &Service{
		repo:         repo,
		roomRepo:     roomRepo,
		rentBillRepo: rentBillRepo,
		rbacService:  domainrbac.NewRbacService(rbacRepo),
		now:          time.Now,
	}
}

// CreateUnit 创建当前账号下的单元。
func (s *Service) CreateUnit(
	ctx context.Context,
	cmd *CreateUnitCommand,
) (*domainunit.Unit, error) {
	accountID, err := appcore.AccountIDFromContext(ctx)
	if err != nil {
		return nil, err
	}
	config, err := toDomainUnitConfig(cmd.JsonExtend, domainunit.DefaultUnitConfig())
	if err != nil {
		return nil, err
	}

	unit, err := domainunit.NewUnit(domainunit.CreateParams{
		AccountID:           accountID,
		Name:                cmd.Name,
		Address:             cmd.Address,
		City:                cmd.City,
		Province:            cmd.Province,
		DefaultMeterItemIDs: cmd.DefaultMeterItemIDs,
		Config:              config,
	})
	if err != nil {
		return nil, err
	}

	return s.repo.Create(ctx, unit)
}

// GetUnit 获取当前账号可访问的单元详情。
func (s *Service) GetUnitInfo(ctx context.Context, id int) (*Summary, error) {
	accountID, err := appcore.AccountIDFromContext(ctx)
	if err != nil {
		return nil, err
	}

	unit, err := s.requireUnitPermission(ctx, accountID, id, domainrbac.PermissionUnitView)
	if err != nil {
		return nil, err
	}

	summaries, err := s.buildUnitSummaries(ctx, accountID, []*domainunit.Unit{unit})
	if err != nil {
		return nil, err
	}
	if !summaries[0].CanViewDetails {
		return nil, domainrbac.ErrForbidden
	}
	return summaries[0], nil
}

// ListUnits 获取当前账号可访问的单元列表。
func (s *Service) ListUnits(
	ctx context.Context,
	query *ListUnitsQuery,
) ([]*Summary, error) {
	accountID, err := appcore.AccountIDFromContext(ctx)
	if err != nil {
		return nil, err
	}

	scope := query.Scope
	if scope == "" {
		scope = domainunit.ListScopeAll
	}

	switch scope {
	case domainunit.ListScopeOwned, domainunit.ListScopeGranted, domainunit.ListScopeAll:
	default:
		return nil, domainunit.ErrInvalidListScope
	}

	units, err := s.repo.List(ctx, domainunit.ListQuery{
		AccountID: accountID,
		Scope:     scope,
	})
	if err != nil {
		return nil, err
	}

	return s.buildUnitSummaries(ctx, accountID, units)
}

// UpdateUnit 更新当前账号可管理的单元。
func (s *Service) UpdateUnit(
	ctx context.Context,
	cmd *UpdateUnitCommand,
) (*domainunit.Unit, error) {
	accountID, err := appcore.AccountIDFromContext(ctx)
	if err != nil {
		return nil, err
	}

	existing, err := s.requireUnitPermission(
		ctx,
		accountID,
		cmd.UnitID,
		domainrbac.PermissionUnitUpdate,
	)
	if err != nil {
		return nil, err
	}
	config, err := toDomainUnitConfig(cmd.JsonExtend, existing.Config)
	if err != nil {
		return nil, err
	}

	unit := &domainunit.Unit{}
	if err := unit.Update(domainunit.UpdateParams{
		ID:                  cmd.UnitID,
		AccountID:           existing.AccountID,
		Name:                cmd.Name,
		Address:             cmd.Address,
		City:                cmd.City,
		Province:            cmd.Province,
		DefaultMeterItemIDs: cmd.DefaultMeterItemIDs,
		Config:              config,
	}); err != nil {
		return nil, err
	}

	updated, err := s.repo.Update(ctx, unit)
	if err != nil {
		return nil, err
	}

	setUnitAccessType(updated, accountID)
	return updated, nil
}

// DeleteUnit 删除当前账号拥有的单元。
func (s *Service) DeleteUnit(ctx context.Context, id int) error {
	accountID, err := appcore.AccountIDFromContext(ctx)
	if err != nil {
		return err
	}

	return s.repo.Delete(ctx, accountID, id)
}

// requireUnitPermission 校验当前账号对单元的权限并标记访问类型。
func (s *Service) requireUnitPermission(
	ctx context.Context,
	accountID string,
	unitID int,
	permissionCode string,
) (*domainunit.Unit, error) {
	err := s.rbacService.RequireUnitPermission(ctx, accountID, unitID, permissionCode)
	if err != nil {
		return nil, err
	}

	unit, err := s.repo.GetByID(ctx, unitID)
	if err != nil {
		return nil, err
	}

	if unit.AccountID == accountID {
		unit.AccessType = domainunit.AccessTypeOwned
	} else {
		unit.AccessType = domainunit.AccessTypeGranted
	}

	return unit, nil
}

// buildUnitSummaries 汇总单元列表的房间统计信息。
func (s *Service) buildUnitSummaries(
	ctx context.Context,
	accountID string,
	units []*domainunit.Unit,
) ([]*Summary, error) {
	summaries := make([]*Summary, 0, len(units))
	rented := false
	currentMonth := ""

	for _, unit := range units {
		setUnitAccessType(unit, accountID)
		canViewDetails, err := s.canViewUnit(ctx, accountID, unit, domainrbac.PermissionUnitView)
		if err != nil {
			return nil, err
		}
		summary := &Summary{
			Summary:        &domainunit.Summary{Unit: unit},
			CanViewDetails: canViewDetails,
		}
		summaries = append(summaries, summary)
		if !canViewDetails {
			continue
		}
		summary.CanViewRooms, err = s.canViewUnit(
			ctx,
			accountID,
			unit,
			domainrbac.PermissionRoomView,
		)
		if err != nil {
			return nil, err
		}
		summary.CanViewBills, err = s.canViewUnit(
			ctx,
			accountID,
			unit,
			domainrbac.PermissionRentBillView,
		)
		if err != nil {
			return nil, err
		}
		if summary.CanViewRooms || summary.CanViewBills {
			rentedRooms, err := s.roomRepo.List(ctx, unit.AccountID, domainroom.ListQuery{
				UnitID: unit.ID, IsActive: &rented, SkipMeterItems: true, IncludeTenancy: true,
			})
			if err != nil {
				return nil, err
			}
			if summary.CanViewRooms {
				summary.RoomCount, err = s.roomRepo.Count(
					ctx,
					unit.AccountID,
					domainroom.ListQuery{UnitID: unit.ID},
				)
				if err != nil {
					return nil, err
				}
				summary.RentedCount = len(rentedRooms)
				summary.OccupancyStatus = unitOccupancyStatus(
					summary.RoomCount,
					summary.RentedCount,
				)
			}
			if summary.CanViewBills {
				cents := 0
				for _, room := range rentedRooms {
					if room.CurrentRent != nil {
						cents += *room.CurrentRent
					} else {
						cents += room.Price
					}
				}
				summary.MonthlyRentAmount = fmt.Sprintf(
					"%s.%02d",
					formatAmountWithComma(cents/100),
					cents%100,
				)
			}
		}
		if summary.CanViewBills {
			if currentMonth == "" {
				currentMonth = s.now().In(unitLocation).Format("2006-01")
			}
			amount, err := s.rentBillRepo.MonthlyCash(ctx, unit.AccountID, unit.ID, currentMonth)
			if err != nil {
				return nil, err
			}
			summary.CurrentMonthReceivedAmount = amount
		}
	}

	return summaries, nil
}

func (s *Service) canViewUnit(
	ctx context.Context,
	accountID string,
	unit *domainunit.Unit,
	permission string,
) (bool, error) {
	if unit.AccountID == accountID {
		return true, nil
	}
	if err := s.rbacService.RequireUnitPermission(ctx, accountID, unit.ID, permission); err != nil {
		if errors.Is(err, domainrbac.ErrForbidden) ||
			errors.Is(err, domainrbac.ErrUnitNotInAccount) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// setUnitAccessType 根据账号与单元归属设置访问类型。
func setUnitAccessType(unit *domainunit.Unit, accountID string) {
	if unit.AccountID == accountID {
		unit.AccessType = domainunit.AccessTypeOwned
	} else {
		unit.AccessType = domainunit.AccessTypeGranted
	}
}

// unitOccupancyStatus 根据房间数量和已租数量计算出租状态。
func unitOccupancyStatus(roomCount int, rentedCount int) string {
	if roomCount > 0 && rentedCount >= roomCount {
		return unitOccupancyStatusFull
	}

	return unitOccupancyStatusVacancy
}

// formatAmountWithComma 将整数金额格式化为千分位字符串。
func formatAmountWithComma(amount int) string {
	text := strconv.Itoa(amount)
	if len(text) <= 3 {
		return text
	}

	prefixLen := len(text) % 3
	if prefixLen == 0 {
		prefixLen = 3
	}

	formatted := text[:prefixLen]
	for i := prefixLen; i < len(text); i += 3 {
		formatted += "," + text[i:i+3]
	}

	return formatted
}
