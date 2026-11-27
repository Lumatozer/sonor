package sonor_db_tables

// Overwritten

type Sonor_DB_Table struct {
	Struct_Name    string
	Indexes        []Sonor_DB_Index
}

type Sonor_DB_Index struct {
	Struct_Name    string
	Field_Name     string
	IsUnique       bool
	JsonKey        string
	Tag            string
}

// Returns `Sonor_DB_Table` for every struct whose names matches `DB_*`.
func GetTables() []Sonor_DB_Table {
	return []Sonor_DB_Table{}
}

// Returns `Sonor_DB_Index` for all fields of every struct whose names matches `DB_*`.
//
// Each field must have a `json:"db_key" db:"index"` can also be db:"unique"
func GetIndexes() []Sonor_DB_Index {
	all_indexes := []Sonor_DB_Index{}

	for _, table := range GetTables() {
		all_indexes = append(all_indexes, table.Indexes...)
	}

	return all_indexes
}