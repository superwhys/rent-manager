package mysql

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	domainroomtype "github.com/superwhys/rent-manager/internal/domain/roomtype"
	"github.com/superwhys/rent-manager/internal/infra/persistence/models"
	"github.com/superwhys/rent-manager/internal/infra/persistence/mysql/query"
)

type RoomTypeRepository struct {
	q *query.Query
}

func NewRoomTypeRepository(client *gorm.DB) *RoomTypeRepository {
	return &RoomTypeRepository{q: query.Use(client)}
}

func (r *RoomTypeRepository) Create(
	ctx context.Context,
	roomType *domainroomtype.RoomType,
) (*domainroomtype.RoomType, error) {
	if err := roomType.Validate(); err != nil {
		return nil, err
	}
	record := &models.RoomType{AccountID: roomType.AccountID, Name: roomType.Name}
	err := r.q.RoomType.WithContext(ctx).Create(record)
	if err != nil {
		if isConstraintError(err) {
			return nil, domainroomtype.ErrNameAlreadyExists
		}
		return nil, err
	}
	return toDomainRoomType(record), nil
}

func (r *RoomTypeRepository) Get(
	ctx context.Context,
	accountID string,
	id int,
) (*domainroomtype.RoomType, error) {
	record, err := r.q.RoomType.WithContext(ctx).
		Where(r.q.RoomType.ID.Eq(id), r.q.RoomType.AccountID.Eq(accountID), r.q.RoomType.DeletedAt.IsNull()).
		Take()
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domainroomtype.ErrNotFound
		}
		return nil, err
	}
	return toDomainRoomType(record), nil
}

func (r *RoomTypeRepository) List(
	ctx context.Context,
	query domainroomtype.ListQuery,
) ([]*domainroomtype.RoomType, error) {
	q := r.q.RoomType.WithContext(ctx).
		Where(r.q.RoomType.AccountID.Eq(query.AccountID), r.q.RoomType.DeletedAt.IsNull())
	if query.Name != "" {
		q = q.Where(contains(r.q.RoomType.Name, query.Name))
	}
	if query.Limit > 0 {
		q = q.Limit(query.Limit)
	}
	if query.Offset > 0 {
		q = q.Offset(query.Offset)
	}
	records, err := q.Order(r.q.RoomType.ID.Desc()).Find()
	if err != nil {
		return nil, err
	}
	return toDomainRoomTypes(records), nil
}

func (r *RoomTypeRepository) Update(
	ctx context.Context,
	roomType *domainroomtype.RoomType,
) (*domainroomtype.RoomType, error) {
	if err := roomType.Validate(); err != nil {
		return nil, err
	}
	_, err := r.q.RoomType.WithContext(ctx).
		Where(r.q.RoomType.ID.Eq(roomType.ID), r.q.RoomType.AccountID.Eq(roomType.AccountID), r.q.RoomType.DeletedAt.IsNull()).
		Update(r.q.RoomType.Name, roomType.Name)
	if err != nil {
		if isConstraintError(err) {
			return nil, domainroomtype.ErrNameAlreadyExists
		}
		return nil, err
	}
	return r.Get(ctx, roomType.AccountID, roomType.ID)
}

func (r *RoomTypeRepository) Delete(ctx context.Context, accountID string, id int) error {
	return query.Use(r.q.UnderlyingDB().WithContext(ctx)).Transaction(func(tx *query.Query) error {
		rt, room := tx.RoomType, tx.Room
		if _, err := rt.WithContext(ctx).
			Where(rt.ID.Eq(id), rt.AccountID.Eq(accountID), rt.DeletedAt.IsNull()).
			Clauses(clause.Locking{Strength: "UPDATE"}).Take(); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domainroomtype.ErrNotFound
			}
			return err
		}
		count, err := room.WithContext(ctx).
			Where(room.RoomTypeID.Eq(id), room.DeletedAt.IsNull()).
			Count()
		if err != nil {
			return err
		}
		if count > 0 {
			return domainroomtype.ErrRoomTypeHasRooms
		}
		_, err = rt.WithContext(ctx).
			Where(rt.ID.Eq(id), rt.AccountID.Eq(accountID)).
			Update(rt.DeletedAt, time.Now())
		return err
	})
}

func toDomainRoomType(record *models.RoomType) *domainroomtype.RoomType {
	return &domainroomtype.RoomType{
		ID:        record.ID,
		AccountID: record.AccountID,
		Name:      record.Name,
		CreatedAt: record.CreatedAt,
		UpdatedAt: record.UpdatedAt,
		DeletedAt: record.DeletedAt,
	}
}

func toDomainRoomTypes(records []*models.RoomType) []*domainroomtype.RoomType {
	roomTypes := make([]*domainroomtype.RoomType, 0, len(records))
	for _, record := range records {
		roomTypes = append(roomTypes, toDomainRoomType(record))
	}
	return roomTypes
}
