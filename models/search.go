package models

import (
	"database/sql"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type SearchResult struct {
	ID       int     `json:"id"`
	Title    string  `json:"title"`
	Subtitle string  `json:"subtitle"`
	Score    float64 `json:"score"`
	ParentID int     `json:"parent_id,omitempty"`
}

type searchConfig struct {
	table        string
	titleExpr    string
	subtitleExpr string
	parentExpr   string
}

var searchConfigs = map[string]searchConfig{
	"raw_material": {
		table:        "raw_materials t",
		titleExpr:    "t.name",
		subtitleExpr: "CONCAT_WS(' / ', NULLIF(t.spec, ''), NULLIF(t.color_name, ''), NULLIF(t.color_code, ''))",
	},
	"product": {
		table:        "products t",
		titleExpr:    "t.name",
		subtitleExpr: "CONCAT_WS(' / ', NULLIF(t.spec, ''), NULLIF(t.color_name, ''), NULLIF(t.color_code, ''))",
	},
	"order": {
		table:        "orders t",
		titleExpr:    "t.order_no",
		subtitleExpr: "CONCAT_WS(' / ', NULLIF(t.customer_name, ''), NULLIF(t.region, ''))",
	},
	"customer": {
		table:        "customers t",
		titleExpr:    "COALESCE(NULLIF(t.full_name, ''), t.name)",
		subtitleExpr: "CONCAT_WS(' / ', NULLIF(t.code, ''), NULLIF(t.phone, ''), NULLIF(t.country_region, ''))",
	},
	"expense": {
		table:        "expenses t",
		titleExpr:    "t.expense_no",
		subtitleExpr: "CONCAT_WS(' / ', NULLIF(t.counterparty_name, ''), NULLIF(t.category, ''))",
	},
	"purchase_material": {
		table:        "purchase_materials t",
		titleExpr:    "t.material_name",
		subtitleExpr: "CONCAT_WS(' / ', NULLIF(t.spec, ''), NULLIF(t.supplier, ''))",
		parentExpr:   "t.purchase_order_id",
	},
}

func parseSearchTerms(query string) []string {
	fields := strings.FieldsFunc(query, func(r rune) bool {
		return unicode.IsSpace(r) || r == ',' || r == '，' || r == ';' || r == '；'
	})
	result := make([]string, 0, len(fields))
	for _, field := range fields {
		if field != "" {
			result = append(result, field)
		}
	}
	return result
}

func sanitizeFulltextTerm(term string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '+', '-', '>', '<', '(', ')', '~', '*', '"', '@':
			return ' '
		default:
			return r
		}
	}, term)
}

func SearchEntity(entity, query string, limit int) ([]SearchResult, error) {
	config, ok := searchConfigs[entity]
	if !ok {
		return nil, fmt.Errorf("不支持的搜索类型")
	}
	if config.parentExpr == "" {
		config.parentExpr = "0"
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return []SearchResult{}, nil
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	terms := parseSearchTerms(query)
	if len(terms) == 0 {
		return []SearchResult{}, nil
	}
	allLongEnough := true
	for _, term := range terms {
		if utf8.RuneCountInString(term) < 2 {
			allLongEnough = false
			break
		}
	}

	titleExact := query
	titlePrefix := query + "%"
	likeQuery := "%" + query + "%"
	var sqlText string
	args := make([]interface{}, 0, len(terms)+8)

	if allLongEnough {
		boolParts := make([]string, 0, len(terms))
		for _, term := range terms {
			term = strings.TrimSpace(sanitizeFulltextTerm(term))
			if term != "" {
				boolParts = append(boolParts, "+"+term)
			}
		}
		booleanQuery := strings.Join(boolParts, " ")
		sqlText = fmt.Sprintf(`SELECT t.id, (%s) AS title, (%s) AS subtitle, (%s) AS parent_id,
			(MATCH(t.search_text) AGAINST (? IN NATURAL LANGUAGE MODE) * 10
			 + CASE WHEN (%s) = ? THEN 1000
			        WHEN (%s) LIKE ? THEN 200
			        WHEN t.search_text LIKE ? THEN 50
			        ELSE 0 END) AS score
			FROM %s
			WHERE MATCH(t.search_text) AGAINST (? IN BOOLEAN MODE)
			ORDER BY score DESC, title ASC
			LIMIT ?`, config.titleExpr, config.subtitleExpr, config.parentExpr, config.titleExpr, config.titleExpr, config.table)
		args = append(args, booleanQuery, titleExact, titlePrefix, likeQuery, booleanQuery, limit)
	} else {
		whereParts := make([]string, 0, len(terms))
		for range terms {
			whereParts = append(whereParts, "t.search_text LIKE ?")
		}
		sqlText = fmt.Sprintf(`SELECT t.id, (%s) AS title, (%s) AS subtitle, (%s) AS parent_id,
			(CASE WHEN (%s) = ? THEN 1000
			      WHEN (%s) LIKE ? THEN 200
			      WHEN t.search_text LIKE ? THEN 50
			      ELSE 0 END) AS score
			FROM %s
			WHERE %s
			ORDER BY score DESC, title ASC
			LIMIT ?`, config.titleExpr, config.subtitleExpr, config.parentExpr, config.titleExpr, config.titleExpr, config.table, strings.Join(whereParts, " AND "))
		args = append(args, titleExact, titlePrefix, likeQuery)
		for _, term := range terms {
			args = append(args, "%"+term+"%")
		}
		args = append(args, limit)
	}

	rows, err := DB.Query(sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []SearchResult
	for rows.Next() {
		var item SearchResult
		var title, subtitle sql.NullString
		if err := rows.Scan(&item.ID, &title, &subtitle, &item.ParentID, &item.Score); err != nil {
			return nil, err
		}
		item.Title = title.String
		item.Subtitle = subtitle.String
		result = append(result, item)
	}
	return result, rows.Err()
}

func ensureFulltextNGramIndex(table, indexName, column string) error {
	var count int
	err := DB.QueryRow(`
		SELECT COUNT(*)
		FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA = DATABASE()
		  AND TABLE_NAME = ?
		  AND INDEX_NAME = ?
	`, table, indexName).Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	_, err = DB.Exec(fmt.Sprintf("CREATE FULLTEXT INDEX `%s` ON `%s` (`%s`) WITH PARSER ngram", indexName, table, column))
	return err
}

// EnsureSearchIndexes 为主要业务表建立 MySQL 8 ngram 全文索引。
func EnsureSearchIndexes() error {
	configs := []struct {
		table      string
		definition string
		index      string
	}{
		{"raw_materials", "TEXT GENERATED ALWAYS AS (CONCAT_WS(' ', name, COALESCE(spec, ''), COALESCE(material_category, ''), COALESCE(color_code, ''), COALESCE(color_name, ''), COALESCE(unit, ''))) STORED", "ft_raw_materials_search"},
		{"products", "TEXT GENERATED ALWAYS AS (CONCAT_WS(' ', name, COALESCE(spec, ''), COALESCE(packaging, ''), COALESCE(unit, ''), COALESCE(color_code, ''), COALESCE(color_name, ''))) STORED", "ft_products_search"},
		{"orders", "TEXT GENERATED ALWAYS AS (CONCAT_WS(' ', order_no, customer_name, COALESCE(region, ''), COALESCE(customer_address, ''), COALESCE(customer_phone, ''), COALESCE(prepared_by, ''), COALESCE(remark, ''))) STORED", "ft_orders_search"},
		{"customers", "TEXT GENERATED ALWAYS AS (CONCAT_WS(' ', code, name, COALESCE(full_name, ''), COALESCE(phone, ''), COALESCE(address, ''), COALESCE(customer_type, ''), COALESCE(status, ''), COALESCE(level, ''), COALESCE(country_region, ''), COALESCE(source, ''), COALESCE(risk_level, ''), COALESCE(remark, ''))) STORED", "ft_customers_search"},
		{"expenses", "TEXT GENERATED ALWAYS AS (CONCAT_WS(' ', expense_no, category, COALESCE(counterparty_type, ''), COALESCE(counterparty_name, ''), COALESCE(payment_status, ''), COALESCE(payment_method, ''), COALESCE(remark, ''))) STORED", "ft_expenses_search"},
		{"purchase_materials", "TEXT GENERATED ALWAYS AS (CONCAT_WS(' ', material_name, COALESCE(material_type, ''), COALESCE(spec, ''), COALESCE(unit, ''), COALESCE(supplier, ''), COALESCE(remark, ''))) STORED", "ft_purchase_materials_search"},
	}
	for _, config := range configs {
		if err := ensureColumn(config.table, "search_text", config.definition); err != nil {
			return err
		}
		if err := ensureFulltextNGramIndex(config.table, config.index, "search_text"); err != nil {
			return err
		}
	}
	return nil
}
