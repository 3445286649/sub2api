package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

func registerTicketRoutes(authenticated *gin.RouterGroup, h *handler.Handlers) {
	if h.Ticket == nil {
		return
	}
	tickets := authenticated.Group("/tickets")
	tickets.GET("", h.Ticket.List)
	tickets.GET("/stats", h.Ticket.Stats)
	tickets.POST("", h.Ticket.Create)
	tickets.POST("/attachments", h.Ticket.UploadAttachment)
	tickets.DELETE("/attachments/:attachmentId", h.Ticket.DeletePendingAttachment)
	tickets.GET("/:id", h.Ticket.Detail)
	tickets.GET("/:id/attachments/:attachmentId", h.Ticket.GetAttachment)
	tickets.POST("/:id/read", h.Ticket.MarkRead)
	tickets.POST("/:id/replies", h.Ticket.Reply)
	tickets.PATCH("/:id", h.Ticket.Update)
}

func registerAdminTicketRoutes(admin *gin.RouterGroup, h *handler.Handlers) {
	if h.Ticket == nil {
		return
	}
	tickets := admin.Group("/tickets")
	tickets.GET("", h.Ticket.AdminList)
	tickets.POST("", h.Ticket.AdminCreate)
	tickets.POST("/attachments", h.Ticket.AdminUploadAttachment)
	tickets.DELETE("/attachments/:attachmentId", h.Ticket.AdminDeletePendingAttachment)
	tickets.GET("/stats", h.Ticket.AdminStats)
	tickets.GET("/:id", h.Ticket.AdminDetail)
	tickets.GET("/:id/attachments/:attachmentId", h.Ticket.AdminGetAttachment)
	tickets.POST("/:id/read", h.Ticket.AdminMarkRead)
	tickets.POST("/:id/replies", h.Ticket.AdminReply)
	tickets.PATCH("/:id", h.Ticket.AdminUpdate)
}
