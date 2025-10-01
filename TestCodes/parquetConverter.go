package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/xitongsys/parquet-go-source/local"
	"github.com/xitongsys/parquet-go/writer"
	_ "modernc.org/sqlite"
)

type Row struct {
	// Define your table schema here (adjust based on your SQLite table)
	ID         int64   `parquet:"name=id, type=INT64"`
	DateColumn string  `parquet:"name=date_column, type=UTF8"`
	Value      float64 `parquet:"name=value, type=DOUBLE"`
	// Add more fields as needed
}

func main() {
	// Configuration
	sqliteDBPath := "your_database.sqlite" // Replace with your SQLite file path
	outputDir := "parquet_output"          // Output directory for Parquet files
	tableName := "your_table"              // Replace with your table name
	partitionCol := "date_column"          // Replace with partitioning column or "" for no partitioning
	chunkSize := 100000                    // Rows per chunk

	// Create output directory
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		log.Fatalf("Failed to create output directory: %v", err)
	}

	// Connect to SQLite
	db, err := sql.Open("sqlite", sqliteDBPath)
	if err != nil {
		log.Fatalf("Failed to connect to SQLite: %v", err)
	}
	defer db.Close()

	// Get total row count
	var totalRows int
	err = db.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s", tableName)).Scan(&totalRows)
	if err != nil {
		log.Fatalf("Failed to get row count: %v", err)
	}
	fmt.Printf("Total rows to process: %d\n", totalRows)

	// Query rows in chunks
	query := fmt.Sprintf("SELECT * FROM %s", tableName)
	rows, err := db.Query(query)
	if err != nil {
		log.Fatalf("Failed to query rows: %v", err)
	}
	defer rows.Close()

	// Get column names and types
	columns, err := rows.Columns()
	if err != nil {
		log.Fatalf("Failed to get columns: %v", err)
	}

	// Map for partitioning (if enabled)
	partitionMap := make(map[string]*writer.ParquetWriter)

	// Process rows
	count := 0
	for rows.Next() {
		// Create a Row struct (adjust fields to match your table)
		row := Row{}
		// Use interface{} slice to handle dynamic columns
		values := make([]interface{}, len(columns))
		valuePtrs := make([]interface{}, len(columns))
		for i := range values {
			valuePtrs[i] = &values[i]
		}
		if err := rows.Scan(valuePtrs...); err != nil {
			log.Printf("Failed to scan row: %v", err)
			continue
		}

		// Populate Row struct (example mapping, adjust as needed)
		for i, col := range columns {
			switch col {
			case "id":
				if v, ok := values[i].(int64); ok {
					row.ID = v
				}
			case "date_column":
				if v, ok := values[i].(string); ok {
					row.DateColumn = v
				}
			case "value":
				if v, ok := values[i].(float64); ok {
					row.Value = v
				}
			}
		}

		// Determine output file based on partitioning
		var parquetFile string
		if partitionCol != "" && row.DateColumn != "" {
			parquetFile = filepath.Join(outputDir, fmt.Sprintf("%s=%s", partitionCol, row.DateColumn), "data.parquet")
		} else {
			parquetFile = filepath.Join(outputDir, fmt.Sprintf("%s.parquet", tableName))
		}

		// Create or get Parquet writer
		pw, exists := partitionMap[parquetFile]
		if !exists {
			if partitionCol != "" {
				if err := os.MkdirAll(filepath.Dir(parquetFile), 0755); err != nil {
					log.Printf("Failed to create partition directory: %v", err)
					continue
				}
			}
			fw, err := local.NewLocalFileWriter(parquetFile)
			if err != nil {
				log.Printf("Failed to create Parquet file %s: %v", parquetFile, err)
				continue
			}
			pw, err = writer.NewParquetWriter(fw, new(Row), 4)
			if err != nil {
				log.Printf("Failed to create Parquet writer: %v", err)
				fw.Close()
				continue
			}
			partitionMap[parquetFile] = pw
		}

		// Write row to Parquet
		if err := pw.Write(row); err != nil {
			log.Printf("Failed to write row to Parquet: %v", err)
		}

		count++
		if count%chunkSize == 0 {
			fmt.Printf("Processed %d/%d rows\n", count, totalRows)
		}
	}

	// Close all Parquet writers
	for file, pw := range partitionMap {
		if err := pw.WriteStop(); err != nil {
			log.Printf("Failed to close Parquet writer for %s: %v", file, err)
		}
	}
	fmt.Printf("Conversion complete. Parquet files saved to %s\n", outputDir)
}
