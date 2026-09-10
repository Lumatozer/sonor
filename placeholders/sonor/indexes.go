package sonor

type Index struct {
    Struct_Name    string
    Field_Name     string
    IsUnique       bool
    JsonKey        string
    Tag            string
}

// Returns `Index` for all fields of every struct whose names matches `DB_*`.
//
// Each field must have a `json:"db_key" db:"index"` can also be db:"unique"
func GetIndexes() []Index {
    return make([]Index, 0)
}