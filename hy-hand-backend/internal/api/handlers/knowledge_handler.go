package handlers

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/hy-hand/backend/internal/database/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type KnowledgeHandler struct{ db *gorm.DB }

func NewKnowledgeHandler(db *gorm.DB) *KnowledgeHandler { return &KnowledgeHandler{db: db} }

type passage struct {
	Title  string `json:"title" binding:"required,max=160"`
	Source string `json:"source" binding:"required,max=500"`
	Text   string `json:"text" binding:"required,max=12000"`
}

var revisionPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func (h *KnowledgeHandler) Store(c *gin.Context) {
	var input struct {
		Revision string    `json:"revision" binding:"required"`
		Workflow string    `json:"workflow" binding:"required,max=48"`
		Sections []passage `json:"sections" binding:"required,min=1,max=40,dive"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
	if c.ShouldBindJSON(&input) != nil || !revisionPattern.MatchString(input.Revision) {
		c.JSON(400, gin.H{"error": "知识版本或资料格式有误"})
		return
	}
	raw, _ := json.Marshal(input.Sections)
	if len(raw) > 64000 {
		c.JSON(400, gin.H{"error": "单个知识版本最多 64 KB"})
		return
	}
	item := models.KnowledgeRevision{Revision: input.Revision, Workflow: input.Workflow, Sections: raw}
	tx := h.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&item)
	if tx.Error != nil {
		c.JSON(500, gin.H{"error": "知识保存失败"})
		return
	}
	if tx.RowsAffected == 0 {
		var existing models.KnowledgeRevision
		var sections []passage
		if h.db.First(&existing, "revision = ?", input.Revision).Error != nil || json.Unmarshal(existing.Sections, &sections) != nil {
			c.JSON(500, gin.H{"error": "知识读取失败"})
			return
		}
		saved, _ := json.Marshal(sections)
		if string(saved) != string(raw) || existing.Workflow != input.Workflow {
			c.JSON(409, gin.H{"error": "此版本已保存其他资料"})
			return
		}
	}
	c.JSON(200, gin.H{"revision": input.Revision, "sections": len(input.Sections)})
}

func (h *KnowledgeHandler) Get(c *gin.Context) {
	var item models.KnowledgeRevision
	if h.db.First(&item, "revision = ?", c.Param("revision")).Error != nil {
		c.JSON(404, gin.H{"error": "知识版本不可用"})
		return
	}
	var sections []passage
	if json.Unmarshal(item.Sections, &sections) != nil {
		c.JSON(500, gin.H{"error": "知识读取失败"})
		return
	}
	query := strings.ToLower(strings.TrimSpace(c.Query("q")))
	matches := make([]passage, 0, len(sections))
	for _, section := range sections {
		if strings.Contains(strings.ToLower(section.Title+" "+section.Text+" "+section.Source), query) {
			matches = append(matches, section)
		}
	}
	c.JSON(200, gin.H{"workflow": item.Workflow, "revision": item.Revision, "sections": matches})
}
