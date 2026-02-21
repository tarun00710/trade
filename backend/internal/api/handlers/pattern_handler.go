package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/tarun/trading-alert-backend/internal/market"
	"github.com/tarun/trading-alert-backend/internal/patterns"
	"github.com/tarun/trading-alert-backend/internal/storage"
)

// PatternHandler handles pattern-related HTTP requests
type PatternHandler struct {
	repo storage.Repository
}

// NewPatternHandler creates a new pattern handler
func NewPatternHandler(repo storage.Repository) *PatternHandler {
	return &PatternHandler{
		repo: repo,
	}
}

// GetPatterns returns all patterns with optional filtering and pagination
func (h *PatternHandler) GetPatterns(c *gin.Context) {
	filter := patterns.PatternFilter{}

	// Parse query parameters
	if symbol := c.Query("symbol"); symbol != "" {
		filter.Symbol = symbol
	}

	if timeframe := c.Query("timeframe"); timeframe != "" {
		filter.Timeframe = market.Timeframe(timeframe)
	}

	if patternType := c.Query("type"); patternType != "" {
		filter.PatternType = patterns.PatternType(patternType)
	}

	if isFilled := c.Query("is_filled"); isFilled != "" {
		filled := isFilled == "true"
		filter.IsFilled = &filled
	}

	if limitStr := c.Query("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil && limit > 0 {
			filter.Limit = limit
		}
	} else {
		filter.Limit = 50 // Default limit
	}

	if offsetStr := c.Query("offset"); offsetStr != "" {
		if offset, err := strconv.Atoi(offsetStr); err == nil && offset >= 0 {
			filter.Offset = offset
		}
	}

	patternList, err := h.repo.GetPatterns(c.Request.Context(), filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"patterns": patternList,
		"count":    len(patternList),
		"limit":    filter.Limit,
		"offset":   filter.Offset,
	})
}

// GetActivePatterns returns only active (unfilled) patterns
func (h *PatternHandler) GetActivePatterns(c *gin.Context) {
	isFilled := false
	filter := patterns.PatternFilter{
		IsFilled: &isFilled,
		Limit:    100,
	}

	if symbol := c.Query("symbol"); symbol != "" {
		filter.Symbol = symbol
	}

	if timeframe := c.Query("timeframe"); timeframe != "" {
		filter.Timeframe = market.Timeframe(timeframe)
	}

	patternList, err := h.repo.GetPatterns(c.Request.Context(), filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"patterns": patternList,
		"count":    len(patternList),
	})
}

// GetPattern returns a single pattern by ID
func (h *PatternHandler) GetPattern(c *gin.Context) {
	id := c.Param("id")

	pattern, err := h.repo.GetPattern(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if pattern == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "pattern not found"})
		return
	}

	c.JSON(http.StatusOK, pattern)
}

// GetPatternsBySymbol returns patterns for a specific symbol
func (h *PatternHandler) GetPatternsBySymbol(c *gin.Context) {
	symbol := c.Param("symbol")

	filter := patterns.PatternFilter{
		Symbol: symbol,
		Limit:  50,
	}

	if limitStr := c.Query("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil && limit > 0 {
			filter.Limit = limit
		}
	}

	patternList, err := h.repo.GetPatterns(c.Request.Context(), filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"symbol":   symbol,
		"patterns": patternList,
		"count":    len(patternList),
	})
}

// GetPatternsByTimeframe returns patterns for a specific timeframe
func (h *PatternHandler) GetPatternsByTimeframe(c *gin.Context) {
	timeframe := c.Param("timeframe")

	if !market.IsValidTimeframe(timeframe) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid timeframe"})
		return
	}

	filter := patterns.PatternFilter{
		Timeframe: market.Timeframe(timeframe),
		Limit:     50,
	}

	if limitStr := c.Query("limit"); limitStr != "" {
		if limit, err := strconv.Atoi(limitStr); err == nil && limit > 0 {
			filter.Limit = limit
		}
	}

	patternList, err := h.repo.GetPatterns(c.Request.Context(), filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"timeframe": timeframe,
		"patterns":  patternList,
		"count":     len(patternList),
	})
}

// GetStats returns pattern statistics
func (h *PatternHandler) GetStats(c *gin.Context) {
	stats, err := h.repo.GetPatternStats(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, stats)
}

// DeletePattern deletes a pattern by ID
func (h *PatternHandler) DeletePattern(c *gin.Context) {
	id := c.Param("id")

	err := h.repo.DeletePattern(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "pattern deleted"})
}
