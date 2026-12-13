package meterreading

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	appcore "github.com/superwhys/rent-manager/internal/app"
	domainmeteritem "github.com/superwhys/rent-manager/internal/domain/meteritem"
	domainmeterreading "github.com/superwhys/rent-manager/internal/domain/meterreading"
	domainrbac "github.com/superwhys/rent-manager/internal/domain/rbac"
	domainroom "github.com/superwhys/rent-manager/internal/domain/room"
	domainunit "github.com/superwhys/rent-manager/internal/domain/unit"
)

const (
	testAccountID10 = "000000000000000000000000000000000000000000000000000000000000000a"
	testAccountID20 = "0000000000000000000000000000000000000000000000000000000000000014"
)

func TestGetRoomMonthReadingsPreviousReading(t *testing.T) {
	zero, previous := 0.0, 12.0
	tests := []struct {
		name         string
		periodMonth  string
		calcType     string
		latest       *domainmeterreading.MeterReading
		recorded     *domainmeterreading.MeterReading
		wantPrevious *float64
		wantPeriod   string
		wantRecorded bool
	}{
		{
			name: "上个月读数自动带入", periodMonth: "2026-10",
			calcType: domainmeteritem.CalcTypeDifference,
			latest: &domainmeterreading.MeterReading{
				RoomID: 11, MeterItemID: 1, PeriodMonth: "2026-09", CurrentReading: 12,
			},
			wantPrevious: &previous, wantPeriod: "2026-09",
		},
		{
			name: "上个月零读数仍自动带入", periodMonth: "2026-10",
			calcType: domainmeteritem.CalcTypeDifference,
			latest: &domainmeterreading.MeterReading{
				RoomID: 11, MeterItemID: 1, PeriodMonth: "2026-09", CurrentReading: 0,
			},
			wantPrevious: &zero, wantPeriod: "2026-09",
		},
		{
			name: "跨年自动带入", periodMonth: "2026-01",
			calcType: domainmeteritem.CalcTypeDifference,
			latest: &domainmeterreading.MeterReading{
				RoomID: 11, MeterItemID: 1, PeriodMonth: "2025-12", CurrentReading: 12,
			},
			wantPrevious: &previous, wantPeriod: "2025-12",
		},
		{
			name: "断月展示最近历史月份", periodMonth: "2026-10",
			calcType: domainmeteritem.CalcTypeDifference,
			latest: &domainmeterreading.MeterReading{
				RoomID: 11, MeterItemID: 1, PeriodMonth: "2026-08", CurrentReading: 12,
			},
			wantPrevious: &previous, wantPeriod: "2026-08",
		},
		{
			name: "首次抄表保留空表底", periodMonth: "2026-10",
			calcType: domainmeteritem.CalcTypeDifference,
		},
		{
			name: "直接用量项不带入历史", periodMonth: "2026-10",
			calcType: domainmeteritem.CalcTypeDirect,
			latest: &domainmeterreading.MeterReading{
				RoomID: 11, MeterItemID: 1, PeriodMonth: "2026-09", CurrentReading: 12,
			},
		},
		{
			name: "本期已保存保持原表底", periodMonth: "2026-10",
			calcType: domainmeteritem.CalcTypeDifference,
			latest: &domainmeterreading.MeterReading{
				RoomID: 11, MeterItemID: 1, PeriodMonth: "2026-09", CurrentReading: 99,
			},
			recorded: &domainmeterreading.MeterReading{
				ID: 3, RoomID: 11, MeterItemID: 1, PeriodMonth: "2026-10",
				PreviousReading: &previous, CurrentReading: 12, UsageAmount: &zero,
			},
			wantPrevious: &previous, wantRecorded: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := &domainmeteritem.MeterItem{
				ID: 1, Code: "水", Unit: "m3", UnitPrice: 200, CalcType: tt.calcType,
			}
			room := &domainroom.Room{
				ID: 11, UnitID: 7, RoomNo: "101", MeterItems: []*domainmeteritem.MeterItem{item},
			}
			repo := &fakeMeterReadingRepo{
				latestByMeterItemID: map[int]*domainmeterreading.MeterReading{1: tt.latest},
			}
			if tt.recorded != nil {
				repo.listByRoomID = map[int][]*domainmeterreading.MeterReading{11: {tt.recorded}}
			}
			service := &Service{
				repo: repo, roomRepo: &fakeRoomRepo{byID: map[int]*domainroom.Room{11: room}},
				unitRepo: &fakeUnitRepo{byID: map[int]*domainunit.Unit{
					7: {ID: 7, AccountID: testAccountID20},
				}},
				rbacService: &fakeRbacService{},
			}
			ctx := appcore.SetAccountIDToContext(context.Background(), testAccountID20)
			roomMonth, err := service.GetRoomMonthReadings(ctx, &RoomMeterReadingsQuery{
				RoomID: 11, PeriodMonth: tt.periodMonth,
			})
			if err != nil {
				t.Fatalf("GetRoomMonthReadings() error = %v", err)
			}
			response := ToRoomMonthReadingsResponse(roomMonth)
			if len(response.Readings) != 1 {
				t.Fatalf("reading count = %d, want 1", len(response.Readings))
			}
			line := response.Readings[0]
			if tt.wantPrevious == nil {
				if line.PreviousReading != nil {
					t.Fatalf("previous reading = %v, want nil", *line.PreviousReading)
				}
			} else if line.PreviousReading == nil || *line.PreviousReading != *tt.wantPrevious {
				t.Fatalf("previous reading = %v, want %v", line.PreviousReading, *tt.wantPrevious)
			}
			if line.PreviousPeriodMonth != tt.wantPeriod || line.IsRecorded != tt.wantRecorded {
				t.Fatalf("reading source = %q, recorded = %v, want %q, %v",
					line.PreviousPeriodMonth, line.IsRecorded, tt.wantPeriod, tt.wantRecorded)
			}
			encoded, err := json.Marshal(line)
			if err != nil {
				t.Fatal(err)
			}
			var payload map[string]any
			if err := json.Unmarshal(encoded, &payload); err != nil {
				t.Fatal(err)
			}
			if _, ok := payload["previous_reading"]; ok != (tt.wantPrevious != nil) {
				t.Fatalf("previous reading field presence = %v, want %v", ok, tt.wantPrevious != nil)
			}
			if _, ok := payload["previous_period_month"]; ok != (tt.wantPeriod != "") {
				t.Fatalf("source month field presence = %v, want %v", ok, tt.wantPeriod != "")
			}
		})
	}
}

func TestSaveRoomMonthReadingsUsesLatestPreviousReading(t *testing.T) {
	item := &domainmeteritem.MeterItem{
		ID:        1,
		Code:      "水",
		Unit:      "m3",
		UnitPrice: 200,
		CalcType:  domainmeteritem.CalcTypeDifference,
	}
	room := &domainroom.Room{
		ID:         11,
		UnitID:     7,
		RoomNo:     "101",
		MeterItems: []*domainmeteritem.MeterItem{item},
	}
	unit := &domainunit.Unit{ID: 7, AccountID: testAccountID10}
	repo := &fakeMeterReadingRepo{
		latestByMeterItemID: map[int]*domainmeterreading.MeterReading{
			1: {RoomID: 11, MeterItemID: 1, PeriodMonth: "2026-05", CurrentReading: 100},
		},
	}
	rbac := &fakeRbacService{}
	service := &Service{
		repo:        repo,
		roomRepo:    &fakeRoomRepo{byID: map[int]*domainroom.Room{11: room}},
		unitRepo:    &fakeUnitRepo{byID: map[int]*domainunit.Unit{7: unit}},
		rbacService: rbac,
	}
	ctx := appcore.SetAccountIDToContext(context.Background(), testAccountID20)
	inputPrevious := 1.0

	roomMonth, err := service.SaveRoomMonthReadings(ctx, &SaveRoomMonthCommand{
		RoomID:      11,
		PeriodMonth: "2026-06",
		Readings: []MeterReadingInput{
			{MeterItemID: 1, PreviousReading: &inputPrevious, CurrentReading: new(123.0)},
		},
	})
	if err != nil {
		t.Fatalf("SaveRoomMonthReadings() error = %v", err)
	}
	if len(repo.saved) != 1 {
		t.Fatalf("saved count = %d, want 1", len(repo.saved))
	}
	saved := repo.saved[0]
	if saved.PreviousReading == nil || *saved.PreviousReading != 100 {
		t.Fatalf("previous reading = %v, want 100", saved.PreviousReading)
	}
	if saved.UsageAmount == nil || *saved.UsageAmount != 23 {
		t.Fatalf("usage amount = %v, want 23", saved.UsageAmount)
	}
	if saved.ReaderID == nil || *saved.ReaderID != testAccountID20 {
		t.Fatalf("reader id = %v, want 20", saved.ReaderID)
	}
	if roomMonth.TotalFee != 4600 {
		t.Fatalf("total fee = %d, want 4600", roomMonth.TotalFee)
	}
	if rbac.permissionCode != domainrbac.PermissionMeterReadingManage {
		t.Fatalf(
			"permission = %q, want %q",
			rbac.permissionCode,
			domainrbac.PermissionMeterReadingManage,
		)
	}
}

func TestSaveRoomMonthReadingsRequiresFirstBaseline(t *testing.T) {
	item := &domainmeteritem.MeterItem{
		ID:        1,
		Code:      "水",
		Unit:      "m3",
		UnitPrice: 200,
		CalcType:  domainmeteritem.CalcTypeDifference,
	}
	room := &domainroom.Room{
		ID:         11,
		UnitID:     7,
		RoomNo:     "101",
		MeterItems: []*domainmeteritem.MeterItem{item},
	}
	unit := &domainunit.Unit{ID: 7, AccountID: testAccountID20}
	repo := &fakeMeterReadingRepo{}
	service := &Service{
		repo:        repo,
		roomRepo:    &fakeRoomRepo{byID: map[int]*domainroom.Room{11: room}},
		unitRepo:    &fakeUnitRepo{byID: map[int]*domainunit.Unit{7: unit}},
		rbacService: &fakeRbacService{},
	}
	ctx := appcore.SetAccountIDToContext(context.Background(), testAccountID20)

	_, err := service.SaveRoomMonthReadings(ctx, &SaveRoomMonthCommand{
		RoomID:      11,
		PeriodMonth: "2026-06",
		Readings: []MeterReadingInput{
			{MeterItemID: 1, CurrentReading: new(123.0)},
		},
	})
	if !errors.Is(err, domainmeterreading.ErrPreviousReadingRequired) {
		t.Fatalf("error = %v, want ErrPreviousReadingRequired", err)
	}
	if len(repo.saved) != 0 {
		t.Fatalf("saved count = %d, want 0", len(repo.saved))
	}
}

func TestSaveRoomMonthReadingsRejectsUnassignedMeterItem(t *testing.T) {
	item := &domainmeteritem.MeterItem{
		ID:        1,
		Code:      "水",
		Unit:      "m3",
		UnitPrice: 200,
		CalcType:  domainmeteritem.CalcTypeDifference,
	}
	room := &domainroom.Room{
		ID:         11,
		UnitID:     7,
		RoomNo:     "101",
		MeterItems: []*domainmeteritem.MeterItem{item},
	}
	unit := &domainunit.Unit{ID: 7, AccountID: testAccountID20}
	repo := &fakeMeterReadingRepo{}
	service := &Service{
		repo:        repo,
		roomRepo:    &fakeRoomRepo{byID: map[int]*domainroom.Room{11: room}},
		unitRepo:    &fakeUnitRepo{byID: map[int]*domainunit.Unit{7: unit}},
		rbacService: &fakeRbacService{},
	}
	ctx := appcore.SetAccountIDToContext(context.Background(), testAccountID20)
	previous := 100.0

	_, err := service.SaveRoomMonthReadings(ctx, &SaveRoomMonthCommand{
		RoomID:      11,
		PeriodMonth: "2026-06",
		Readings: []MeterReadingInput{
			{MeterItemID: 2, PreviousReading: &previous, CurrentReading: new(123.0)},
		},
	})
	if !errors.Is(err, domainmeterreading.ErrRoomMeterItemNotAssigned) {
		t.Fatalf("error = %v, want ErrRoomMeterItemNotAssigned", err)
	}
	if len(repo.saved) != 0 {
		t.Fatalf("saved count = %d, want 0", len(repo.saved))
	}
}

type fakeMeterReadingRepo struct {
	listByRoomID        map[int][]*domainmeterreading.MeterReading
	latestByMeterItemID map[int]*domainmeterreading.MeterReading
	saved               []*domainmeterreading.MeterReading
}

func (r *fakeMeterReadingRepo) Create(
	ctx context.Context,
	accountID string,
	reading *domainmeterreading.MeterReading,
) (*domainmeterreading.MeterReading, error) {
	return reading, nil
}

func (r *fakeMeterReadingRepo) Get(
	ctx context.Context,
	accountID string,
	id int,
) (*domainmeterreading.MeterReading, error) {
	return nil, domainmeterreading.ErrNotFound
}

func (r *fakeMeterReadingRepo) GetByRoomMeterItemPeriod(
	ctx context.Context,
	accountID string,
	roomID int,
	meterItemID int,
	periodMonth string,
) (*domainmeterreading.MeterReading, error) {
	return nil, domainmeterreading.ErrNotFound
}

func (r *fakeMeterReadingRepo) GetLatestBeforePeriod(
	ctx context.Context,
	accountID string,
	roomID int,
	meterItemID int,
	periodMonth string,
) (*domainmeterreading.MeterReading, error) {
	reading := r.latestByMeterItemID[meterItemID]
	if reading == nil {
		return nil, domainmeterreading.ErrNotFound
	}
	return reading, nil
}

func (r *fakeMeterReadingRepo) List(
	ctx context.Context,
	accountID string,
	query domainmeterreading.ListQuery,
) ([]*domainmeterreading.MeterReading, error) {
	if r.listByRoomID == nil {
		return nil, nil
	}
	return r.listByRoomID[query.RoomID], nil
}

func (r *fakeMeterReadingRepo) SaveRoomMonth(
	ctx context.Context,
	accountID string,
	unitID int,
	readings []*domainmeterreading.MeterReading,
) ([]*domainmeterreading.MeterReading, error) {
	r.saved = append([]*domainmeterreading.MeterReading(nil), readings...)
	if r.listByRoomID == nil {
		r.listByRoomID = make(map[int][]*domainmeterreading.MeterReading)
	}
	for _, reading := range readings {
		if reading.ID == 0 {
			reading.ID = reading.MeterItemID
		}
		roomReadings := r.listByRoomID[reading.RoomID]
		replaced := false
		for index, existing := range roomReadings {
			if existing.MeterItemID == reading.MeterItemID &&
				existing.PeriodMonth == reading.PeriodMonth {
				roomReadings[index] = reading
				replaced = true
				break
			}
		}
		if !replaced {
			roomReadings = append(roomReadings, reading)
		}
		r.listByRoomID[reading.RoomID] = roomReadings
	}
	return readings, nil
}

func (r *fakeMeterReadingRepo) Update(
	ctx context.Context,
	accountID string,
	reading *domainmeterreading.MeterReading,
) (*domainmeterreading.MeterReading, error) {
	return reading, nil
}

func (r *fakeMeterReadingRepo) Delete(ctx context.Context, accountID string, id int) error {
	return nil
}

type fakeRoomRepo struct {
	byID map[int]*domainroom.Room
	list []*domainroom.Room
}

func (r *fakeRoomRepo) Create(
	ctx context.Context,
	accountID string,
	room *domainroom.Room,
) (*domainroom.Room, error) {
	return room, nil
}

func (r *fakeRoomRepo) Get(
	ctx context.Context,
	accountID string,
	id int,
) (*domainroom.Room, error) {
	return r.GetByID(ctx, id)
}

func (r *fakeRoomRepo) GetByID(ctx context.Context, id int) (*domainroom.Room, error) {
	room := r.byID[id]
	if room == nil {
		return nil, domainroom.ErrNotFound
	}
	return room, nil
}

func (r *fakeRoomRepo) List(
	ctx context.Context,
	accountID string,
	query domainroom.ListQuery,
) ([]*domainroom.Room, error) {
	if r.list != nil {
		return r.list, nil
	}
	rooms := make([]*domainroom.Room, 0, len(r.byID))
	for _, room := range r.byID {
		if room.UnitID == query.UnitID {
			rooms = append(rooms, room)
		}
	}
	return rooms, nil
}

func (r *fakeRoomRepo) Count(
	ctx context.Context,
	accountID string,
	query domainroom.ListQuery,
) (int, error) {
	rooms, err := r.List(ctx, accountID, query)
	return len(rooms), err
}

func (r *fakeRoomRepo) Update(
	ctx context.Context,
	accountID string,
	originalUnitID int,
	room *domainroom.Room,
) (*domainroom.Room, error) {
	return room, nil
}

func (r *fakeRoomRepo) Delete(ctx context.Context, accountID string, unitID, id int) error {
	return nil
}

type fakeUnitRepo struct {
	byID map[int]*domainunit.Unit
}

func (r *fakeUnitRepo) Create(
	ctx context.Context,
	unit *domainunit.Unit,
) (*domainunit.Unit, error) {
	return unit, nil
}

func (r *fakeUnitRepo) Get(
	ctx context.Context,
	accountID string,
	id int,
) (*domainunit.Unit, error) {
	return r.GetByID(ctx, id)
}

func (r *fakeUnitRepo) GetByID(ctx context.Context, id int) (*domainunit.Unit, error) {
	unit := r.byID[id]
	if unit == nil {
		return nil, domainunit.ErrNotFound
	}
	return unit, nil
}

func (r *fakeUnitRepo) List(
	ctx context.Context,
	query domainunit.ListQuery,
) ([]*domainunit.Unit, error) {
	units := make([]*domainunit.Unit, 0, len(r.byID))
	for _, unit := range r.byID {
		units = append(units, unit)
	}
	return units, nil
}

func (r *fakeUnitRepo) Update(
	ctx context.Context,
	unit *domainunit.Unit,
) (*domainunit.Unit, error) {
	return unit, nil
}

func (r *fakeUnitRepo) Delete(ctx context.Context, accountID string, id int) error {
	return nil
}

type fakeRbacService struct {
	accountID      string
	unitID         int
	permissionCode string
	err            error
}

func (s *fakeRbacService) RequireUnitPermission(
	ctx context.Context,
	accountID string,
	unitID int,
	permissionCode string,
) error {
	s.accountID = accountID
	s.unitID = unitID
	s.permissionCode = permissionCode
	return s.err
}

var (
	_ domainmeterreading.Repository = (*fakeMeterReadingRepo)(nil)
	_ domainroom.Repository         = (*fakeRoomRepo)(nil)
	_ domainunit.Repository         = (*fakeUnitRepo)(nil)
	_ domainrbac.IRbacService       = (*fakeRbacService)(nil)
)

func TestSaveRequiresExplicitCurrentReading(t *testing.T) {
	ctx := appcore.SetAccountIDToContext(t.Context(), testAccountID10)
	repo := &fakeMeterReadingRepo{}
	service := &Service{
		repo: repo,
		roomRepo: &fakeRoomRepo{
			byID: map[int]*domainroom.Room{
				11: {
					ID:     11,
					UnitID: 7,
					MeterItems: []*domainmeteritem.MeterItem{
						{ID: 1, CalcType: domainmeteritem.CalcTypeDirect},
					},
				},
			},
		},
		unitRepo: &fakeUnitRepo{
			byID: map[int]*domainunit.Unit{7: {ID: 7, AccountID: testAccountID10}},
		},
		rbacService: &fakeRbacService{},
	}
	cmd := &SaveRoomMonthCommand{
		RoomID:      11,
		PeriodMonth: "2026-12",
		Readings:    []MeterReadingInput{{MeterItemID: 1}},
	}
	if _, err := service.SaveRoomMonthReadings(ctx, cmd); err == nil || len(repo.saved) > 0 {
		t.Fatal("omitted reading treated as zero")
	}
	cmd.Readings[0].CurrentReading = new(0.0)
	if _, err := service.SaveRoomMonthReadings(
		ctx,
		cmd,
	); err != nil || len(repo.saved) != 1 ||
		repo.saved[0].CurrentReading != 0 {
		t.Fatalf("explicit zero: %v", err)
	}
}

func TestRecordedBaselineEditableOnlyWithoutPreviousMonth(t *testing.T) {
	for _, tc := range []struct {
		name        string
		hasPrevious bool
	}{
		{"首次表底可纠正", false}, {"后续沿用历史读数", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeMeterReadingRepo{listByRoomID: map[int][]*domainmeterreading.MeterReading{
				11: {
					{
						ID:              3,
						RoomID:          11,
						MeterItemID:     1,
						PeriodMonth:     "2026-10",
						PreviousReading: new(100.0),
						CurrentReading:  123,
						UsageAmount:     new(23.0),
					},
				},
			}}
			if tc.hasPrevious {
				repo.latestByMeterItemID = map[int]*domainmeterreading.MeterReading{
					1: {CurrentReading: 100, PeriodMonth: "2026-09"},
				}
			}
			unit := &domainunit.Unit{ID: 7, AccountID: testAccountID10}
			room := &domainroom.Room{
				ID:     11,
				UnitID: unit.ID,
				MeterItems: []*domainmeteritem.MeterItem{
					{ID: 1, CalcType: domainmeteritem.CalcTypeDifference},
				},
			}
			s := &Service{
				repo:        repo,
				roomRepo:    &fakeRoomRepo{byID: map[int]*domainroom.Room{11: room}},
				unitRepo:    &fakeUnitRepo{byID: map[int]*domainunit.Unit{7: unit}},
				rbacService: &fakeRbacService{},
			}
			view, err := s.GetRoomMonthReadings(
				appcore.SetAccountIDToContext(t.Context(), testAccountID10),
				&RoomMeterReadingsQuery{RoomID: 11, PeriodMonth: "2026-10"},
			)
			if err != nil {
				t.Fatal(err)
			}
			line := ToRoomMonthReadingsResponse(view).Readings[0]
			if line.CanEditBaseline == tc.hasPrevious {
				t.Fatalf("unexpected baseline availability: %+v", line)
			}
		})
	}
}
