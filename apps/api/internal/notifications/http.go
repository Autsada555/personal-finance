package notifications

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/srkcp/personal-finance/apps/api/internal/identity"
)

type Notification struct {
	ID          uuid.UUID  `json:"id"`
	Type        string     `json:"type"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	DeliveredAt *time.Time `json:"delivered_at,omitempty"`
	ReadAt      *time.Time `json:"read_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}
type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }
func (s *Store) List(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	rows, err := s.pool.Query(c.Request.Context(), `SELECT id,notification_type,title,body,delivered_at,read_at,created_at FROM notifications WHERE user_id=$1 ORDER BY created_at DESC,id DESC LIMIT 100`, user.ID)
	if err != nil {
		notificationError(c, http.StatusInternalServerError, "NOTIFICATION_LIST_FAILED", "Unable to load notifications")
		return
	}
	defer rows.Close()
	items := []Notification{}
	for rows.Next() {
		var item Notification
		if err := rows.Scan(&item.ID, &item.Type, &item.Title, &item.Body, &item.DeliveredAt, &item.ReadAt, &item.CreatedAt); err != nil {
			notificationError(c, http.StatusInternalServerError, "NOTIFICATION_LIST_FAILED", "Unable to load notifications")
			return
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"notifications": items}, "meta": gin.H{"count": len(items)}})
}
func (s *Store) Read(c *gin.Context) {
	user, _ := identity.UserFromContext(c)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		notificationError(c, http.StatusNotFound, "NOTIFICATION_NOT_FOUND", "Notification was not found")
		return
	}
	tag, err := s.pool.Exec(c.Request.Context(), `UPDATE notifications SET read_at=COALESCE(read_at,now()) WHERE user_id=$1 AND id=$2`, user.ID, id)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && tag.RowsAffected() != 1 {
		notificationError(c, http.StatusNotFound, "NOTIFICATION_NOT_FOUND", "Notification was not found")
		return
	}
	if err != nil {
		notificationError(c, http.StatusInternalServerError, "NOTIFICATION_UPDATE_FAILED", "Unable to update notification")
		return
	}
	c.Status(http.StatusNoContent)
}
func RegisterRoutes(v1 *gin.RouterGroup, store *Store, authenticate, csrf gin.HandlerFunc) {
	group := v1.Group("/notifications")
	group.Use(authenticate)
	group.GET("", store.List)
	group.POST("/:id/read", csrf, store.Read)
}
func notificationError(c *gin.Context, status int, code, message string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": message, "request_id": c.Writer.Header().Get("X-Request-ID")}})
}
