package controllers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"belajar_go/config"
	"belajar_go/models"
)

func extractItemInstanceID(path string) string {
	trimmed := strings.Trim(path, "/")
	parts := strings.Split(trimmed, "/")

	if len(parts) == 0 {
		return ""
	}

	last := parts[len(parts)-1]

	if last == "item-instances" {
		return ""
	}

	return last
}

func ItemInstanceHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	id := extractItemInstanceID(r.URL.Path)

	switch r.Method {
	case http.MethodGet:
		if id != "" {
			GetItemInstanceByID(w, r, id)
		} else {
			GetItemInstances(w, r)
		}

	case http.MethodPost:
		CreateItemInstance(w, r)

	case http.MethodPut:
		if id == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{
				"message": "ID item instance harus disertakan pada URL path",
			})
			return
		}

		UpdateItemInstance(w, r, id)

	case http.MethodDelete:
		if id == "" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{
				"message": "ID item instance harus disertakan pada URL path",
			})
			return
		}

		DeleteItemInstance(w, r, id)

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Method tidak diizinkan",
		})
	}
}

func GetItemInstances(w http.ResponseWriter, r *http.Request) {
	productIDFilter := r.URL.Query().Get("product_id")
	statusFilter := r.URL.Query().Get("status")
	searchQuery := r.URL.Query().Get("search")

	baseQuery := `
		SELECT
			i.id,
			i.id_products,
			i.asset_code,
			i.status,
			COALESCE(p.product_name, '') AS product_name
		FROM item_instances i
		LEFT JOIN products p ON p.id = i.id_products
		WHERE 1=1
	`

	var conditions []string
	var args []interface{}

	if strings.TrimSpace(productIDFilter) != "" {
		if pid, err := strconv.Atoi(productIDFilter); err == nil {
			conditions = append(conditions, "i.id_products = ?")
			args = append(args, pid)
		}
	}

	if strings.TrimSpace(statusFilter) != "" {
		conditions = append(conditions, "i.status = ?")
		args = append(args, strings.TrimSpace(statusFilter))
	}

	if strings.TrimSpace(searchQuery) != "" {
		conditions = append(
			conditions,
			"(i.asset_code LIKE ? OR p.product_name LIKE ?)",
		)

		term := "%" + strings.TrimSpace(searchQuery) + "%"
		args = append(args, term, term)
	}

	if len(conditions) > 0 {
		baseQuery += " AND " + strings.Join(conditions, " AND ")
	}

	baseQuery += " ORDER BY i.id ASC"

	rows, err := config.DB.Query(baseQuery, args...)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Gagal mengambil data item: " + err.Error(),
		})
		return
	}
	defer rows.Close()

	var items []models.ItemInstance

	for rows.Next() {
		var item models.ItemInstance
		var prodName sql.NullString

		err := rows.Scan(
			&item.ID,
			&item.IDProducts,
			&item.AssetCode,
			&item.Status,
			&prodName,
		)

		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]string{
				"message": "Gagal membaca data item: " + err.Error(),
			})
			return
		}

		item.ProductName = prodName.String
		item.IDUnit = item.ID

		items = append(items, item)
	}

	if err := rows.Err(); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Gagal membaca seluruh data item: " + err.Error(),
		})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Berhasil mengambil data unit item",
		"total":   len(items),
		"data":    items,
	})
}

func GetItemInstanceByID(w http.ResponseWriter, r *http.Request, id string) {
	query := `
		SELECT
			i.id,
			i.id_products,
			i.asset_code,
			i.status,
			COALESCE(p.product_name, '') AS product_name
		FROM item_instances i
		LEFT JOIN products p ON p.id = i.id_products
		WHERE i.id = ?
	`

	var item models.ItemInstance
	var prodName sql.NullString

	err := config.DB.QueryRow(query, id).Scan(
		&item.ID,
		&item.IDProducts,
		&item.AssetCode,
		&item.Status,
		&prodName,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{
				"message": "Unit item dengan ID " + id + " tidak ditemukan",
			})
			return
		}

		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Gagal mengambil data unit item: " + err.Error(),
		})
		return
	}

	item.ProductName = prodName.String
	item.IDUnit = item.ID

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Berhasil mengambil data unit item",
		"data":    item,
	})
}

func CreateItemInstance(w http.ResponseWriter, r *http.Request) {
	var input models.CreateItemInstanceInput

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Format JSON tidak valid",
		})
		return
	}

	productID := input.GetProductID()

	if productID == 0 {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "ID produk (id_products) wajib diisi",
		})
		return
	}

	assetCode := strings.TrimSpace(input.AssetCode)

	if assetCode == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Kode nomor aset (asset_code) wajib diisi",
		})
		return
	}

	if input.Status == "" {
		input.Status = "available"
	}

	validStatus := map[string]bool{
		"available":   true,
		"rented":      true,
		"maintenance": true,
	}

	if !validStatus[input.Status] {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Status tidak valid. Pilihan status: available, rented, maintenance",
		})
		return
	}

	var prodName string

	errProd := config.DB.QueryRow(
		"SELECT product_name FROM products WHERE id = ?",
		productID,
	).Scan(&prodName)

	if errProd != nil {
		if errProd == sql.ErrNoRows {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{
				"message": fmt.Sprintf(
					"Produk dengan ID %d tidak ditemukan di database",
					productID,
				),
			})
			return
		}

		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Gagal memeriksa produk: " + errProd.Error(),
		})
		return
	}

	var existingID int

	errCheck := config.DB.QueryRow(
		"SELECT id FROM item_instances WHERE asset_code = ?",
		assetCode,
	).Scan(&existingID)

	if errCheck == nil {
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]string{
			"message": fmt.Sprintf(
				"Kode aset '%s' sudah terdaftar pada unit lain",
				assetCode,
			),
		})
		return
	}

	if errCheck != sql.ErrNoRows {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Gagal memeriksa kode aset: " + errCheck.Error(),
		})
		return
	}

	query := `
		INSERT INTO item_instances
		(id_products, asset_code, status)
		VALUES (?, ?, ?)
	`

	result, err := config.DB.Exec(
		query,
		productID,
		assetCode,
		input.Status,
	)

	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Gagal menambahkan unit item: " + err.Error(),
		})
		return
	}

	lastID, err := result.LastInsertId()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Gagal mengambil ID unit baru: " + err.Error(),
		})
		return
	}

	createdUnit := models.ItemInstance{
		ID:          uint(lastID),
		IDUnit:      uint(lastID),
		IDProducts:  productID,
		ProductName: prodName,
		AssetCode:   assetCode,
		Status:      input.Status,
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"message": "Unit fisik barang berhasil ditambahkan!",
		"data":    createdUnit,
	})
}

func UpdateItemInstance(w http.ResponseWriter, r *http.Request, id string) {
	var input models.CreateItemInstanceInput

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Format JSON tidak valid",
		})
		return
	}

	productID := input.GetProductID()
	assetCode := strings.TrimSpace(input.AssetCode)

	if productID == 0 || assetCode == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "id_products dan asset_code wajib diisi",
		})
		return
	}

	if input.Status == "" {
		input.Status = "available"
	}

	validStatus := map[string]bool{
		"available":   true,
		"rented":      true,
		"maintenance": true,
	}

	if !validStatus[input.Status] {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Status tidak valid. Pilihan: available, rented, maintenance",
		})
		return
	}

	var productExists int

	errProduct := config.DB.QueryRow(
		"SELECT id FROM products WHERE id = ?",
		productID,
	).Scan(&productExists)

	if errProduct != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Produk tidak ditemukan: " + errProduct.Error(),
		})
		return
	}

	var conflictID int

	errCheck := config.DB.QueryRow(
		"SELECT id FROM item_instances WHERE asset_code = ? AND id != ?",
		assetCode,
		id,
	).Scan(&conflictID)

	if errCheck == nil {
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]string{
			"message": fmt.Sprintf(
				"Kode aset '%s' sudah digunakan oleh unit lain",
				assetCode,
			),
		})
		return
	}

	if errCheck != sql.ErrNoRows {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Gagal memeriksa kode aset: " + errCheck.Error(),
		})
		return
	}

	query := `
		UPDATE item_instances
		SET id_products = ?, asset_code = ?, status = ?
		WHERE id = ?
	`

	result, err := config.DB.Exec(
		query,
		productID,
		assetCode,
		input.Status,
		id,
	)

	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Gagal memperbarui unit item: " + err.Error(),
		})
		return
	}

	rowsAffected, err := result.RowsAffected()

	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Gagal memeriksa hasil update: " + err.Error(),
		})
		return
	}

	if rowsAffected == 0 {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Unit item tidak ditemukan atau tidak ada perubahan",
		})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Unit item dengan ID " + id + " berhasil diperbarui!",
	})
}

func DeleteItemInstance(w http.ResponseWriter, r *http.Request, id string) {
	var currentStatus string

	errStatus := config.DB.QueryRow(
		"SELECT status FROM item_instances WHERE id = ?",
		id,
	).Scan(&currentStatus)

	if errStatus != nil {
		if errStatus == sql.ErrNoRows {
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{
				"message": "Unit item tidak ditemukan",
			})
			return
		}

		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Gagal memeriksa status unit: " + errStatus.Error(),
		})
		return
	}

	if currentStatus == "rented" {
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Tidak dapat menghapus unit fisik: unit sedang disewa",
		})
		return
	}

	query := "DELETE FROM item_instances WHERE id = ?"

	result, err := config.DB.Exec(query, id)

	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "foreign key") ||
			strings.Contains(strings.ToLower(err.Error()), "constraint") {

			w.WriteHeader(http.StatusConflict)
			json.NewEncoder(w).Encode(map[string]string{
				"message": "Tidak dapat menghapus unit fisik: unit memiliki riwayat transaksi peminjaman di database",
			})
			return
		}

		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Gagal menghapus unit item: " + err.Error(),
		})
		return
	}

	rowsAffected, err := result.RowsAffected()

	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Gagal memeriksa hasil penghapusan: " + err.Error(),
		})
		return
	}

	if rowsAffected == 0 {
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]string{
			"message": "Unit item tidak ditemukan",
		})
		return
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Unit item dengan ID " + id + " berhasil dihapus!",
	})
}
