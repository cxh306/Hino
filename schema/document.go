package schema

// Document is the common text and metadata protocol for retrieval components.
type Document struct {
	ID       string         `json:"id"`
	Content  string         `json:"content"`
	MetaData map[string]any `json:"meta_data"`
}

func (d *Document) String() string { return d.Content }

func (d *Document) setMeta(key string, value any) *Document {
	if d.MetaData == nil {
		d.MetaData = make(map[string]any)
	}
	d.MetaData[key] = value
	return d
}

const docMetaDataKeySubIndexes = "_sub_indexes"

func (d *Document) WithSubIndexes(value []string) *Document {
	return d.setMeta(docMetaDataKeySubIndexes, value)
}

func (d *Document) SubIndexes() []string {
	value, _ := d.MetaData[docMetaDataKeySubIndexes].([]string)
	return value
}

const docMetaDataKeyScore = "_score"

func (d *Document) WithScore(value float64) *Document {
	return d.setMeta(docMetaDataKeyScore, value)
}

func (d *Document) Score() float64 {
	value, _ := d.MetaData[docMetaDataKeyScore].(float64)
	return value
}

const docMetaDataKeyExtraInfo = "_extra_info"

func (d *Document) WithExtraInfo(value string) *Document {
	return d.setMeta(docMetaDataKeyExtraInfo, value)
}

func (d *Document) ExtraInfo() string {
	value, _ := d.MetaData[docMetaDataKeyExtraInfo].(string)
	return value
}

const docMetaDataKeyDSLInfo = "_dsl"

func (d *Document) WithDSLInfo(value map[string]any) *Document {
	return d.setMeta(docMetaDataKeyDSLInfo, value)
}

func (d *Document) DSLInfo() map[string]any {
	value, _ := d.MetaData[docMetaDataKeyDSLInfo].(map[string]any)
	return value
}

const docMetaDataKeyDenseVector = "_dense_vector"

func (d *Document) WithDenseVector(value []float64) *Document {
	return d.setMeta(docMetaDataKeyDenseVector, value)
}

func (d *Document) DenseVector() []float64 {
	value, _ := d.MetaData[docMetaDataKeyDenseVector].([]float64)
	return value
}

const docMetaDataKeySparseVector = "_sparse_vector"

func (d *Document) WithSparseVector(value map[int]float64) *Document {
	return d.setMeta(docMetaDataKeySparseVector, value)
}

func (d *Document) SparseVector() map[int]float64 {
	value, _ := d.MetaData[docMetaDataKeySparseVector].(map[int]float64)
	return value
}
