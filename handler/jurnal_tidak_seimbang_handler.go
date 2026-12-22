package handler

import (
	"fmt"
	"net/http"

	"dakotagroup/business-insight-be/db"

	"github.com/gin-gonic/gin"
)

func GetJurnalTidakSeimbang(c *gin.Context) {
	tanggalStart := c.Query("tanggalStart")
	tanggalEnd := c.Query("tanggalEnd")
	cabang := c.Query("cabang")
	if cabang == "" {
		cabang = c.Query("cabang_id")
	}
	if cabang == "" {
		cabang = c.Query("agen_id")
	}
	noJurnal := c.Query("noJurnal")

	ptID := c.Query("pt_id")
	if ptID == "" {
		if val, exists := c.Get("pt_id"); exists {
			ptID = fmt.Sprintf("%v", val)
		}
	}
	database, ok := db.ResolveDB(ptID)
	if !ok {
		database = db.GetDB()
	}

	var args []interface{}
	query := `
		SELECT 
			h.tjurh_no AS no_jurnal,
			CASE 
				WHEN h.tjurh_tanggal IS NULL THEN '-'
				ELSE TO_CHAR(h.tjurh_tanggal::timestamp, 'MM/DD/YYYY') 
			END AS tanggal,
			COALESCE(h.tjurh_type, '-') AS tipe,
			COALESCE(h.tjurh_keterangan, '-') AS keterangan,
			CASE WHEN h.tjurh_deleteyn = 'Y' THEN 'BATAL' ELSE '' END AS status,
			CASE WHEN h.tjurh_postyn = 'Y' THEN 'POSTING' ELSE '' END AS posting,
			COALESCE(SUM(d.tjurd_debet), 0) AS debet,
			COALESCE(SUM(d.tjurd_kredit), 0) AS kredit,
			ABS(COALESCE(SUM(d.tjurd_debet), 0) - COALESCE(SUM(d.tjurd_kredit), 0)) AS selisih
		FROM public.gl_t_jurnalh h
		LEFT JOIN public.gl_t_jurnald d ON h.tjurh_no::text = d.tjurd_tjurhno::text
		LEFT JOIN public.glb_m_agen g ON CAST(d.tjurd_agenid AS VARCHAR) = CAST(g.agen_id AS VARCHAR)
		WHERE COALESCE(h.tjurh_no, '') != ''
	`

	if tanggalStart != "" && tanggalEnd != "" {
		query += " AND h.tjurh_tanggal BETWEEN ? AND ?"
		args = append(args, tanggalStart+" 00:00:00", tanggalEnd+" 23:59:59")
	}

	if cabang != "" && cabang != "PUSAT DAKOTA" && cabang != "HOLDING" && cabang != "PUSAT DAKOTA (HOLDING)" {
		query += " AND (LPAD(TRIM(d.tjurd_agenid::varchar), 3, '0') = LPAD(TRIM(?), 3, '0') OR g.agen_nama = ?)"
		args = append(args, cabang, cabang)
	}

	if noJurnal != "" {
		query += " AND h.tjurh_no ILIKE ?"
		args = append(args, "%"+noJurnal+"%")
	}

	query += `
		GROUP BY h.tjurh_no, h.tjurh_tanggal, h.tjurh_type, h.tjurh_keterangan, h.tjurh_deleteyn, h.tjurh_postyn
		HAVING (COALESCE(SUM(d.tjurd_debet), 0) - COALESCE(SUM(d.tjurd_kredit), 0)) != 0
		ORDER BY h.tjurh_tanggal DESC, h.tjurh_no ASC LIMIT 200
	`

	var results []map[string]interface{}
	if err := database.Raw(query, args...).Scan(&results).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"status": "error", "message": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status": "success",
		"data":   results,
	})
}
