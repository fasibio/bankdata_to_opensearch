package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/opensearch-project/opensearch-go/opensearchutil"
	"github.com/opensearch-project/opensearch-go/v5"
	"github.com/opensearch-project/opensearch-go/v5/opensearchapi"
	"github.com/plaenkler/fints"
)

//go:embed lastSuccessIndexConfig.json
var lastSuccessIndexConfig string

//go:embed bankIndexConfig.json
var bankIndexConfig string

const index = "bank"
const lastSuccessIndex = "lastsuccess"

type Data struct {
	Amount      float64 `json:"amount"`
	Currency    string  `json:"currency"`
	BookingDate string  `json:"booking_date"`
	ValueDate   string  `json:"value_date"`
	Name        string  `json:"name"`
	IBAN        string  `json:"iban"`
	Purpose     string  `json:"purpose"`
	EndToEndID  string  `json:"end_to_end_id"`
	Reference   string  `json:"reference"`
	ReceiveIban string  `json:"receive_iban"`
}

func TransactionToDataSet(t fints.Transaction, receiveIban string) DataSet {
	return DataSet{
		Data: Data{
			Amount:      float64(t.Amount) / float64(100),
			Currency:    t.Currency,
			BookingDate: t.BookingDate,
			ValueDate:   t.ValueDate,
			Name:        t.Name,
			IBAN:        t.IBAN,
			Purpose:     t.Purpose,
			EndToEndID:  t.EndToEndID,
			Reference:   t.Reference,
			ReceiveIban: receiveIban,
		},
		ID: fmt.Sprintf("%s_%s", receiveIban, t.Reference),
	}
}

type LastSuccessfullRunDataSet struct {
	ID   string                 `json:"id"`
	Data LastSuccessfullRunData `json:"data"`
}

type LastSuccessfullRunData struct {
	Date time.Time `json:"date"`
}

type DataSet struct {
	Data Data
	ID   string
}

type Db struct {
	client *opensearchapi.Client
}

func NewDB(ctx context.Context, addresses []string, username, password string) (*Db, error) {
	client, err := opensearchapi.NewClient(opensearchapi.Config{
		Client: opensearch.Config{
			Username:             username,
			Password:             password,
			Addresses:            addresses,
			InsecureSkipVerify:   true,
			DiscoverNodesOnStart: new(false),
		},
	})
	if err != nil {
		return nil, fmt.Errorf("unable to create opensearch client: %w", err)
	}
	db := &Db{
		client: client,
	}
	err = errors.Join(db.CreateLastSuccessIndex(ctx), db.CreateIndex(ctx))
	return db, err
}

func (db *Db) CreateLastSuccessIndex(ctx context.Context) error {
	_, err := db.client.Index.Exists(ctx, &opensearchapi.IndicesExistsReq{Indices: []string{lastSuccessIndex}})
	if err == nil {
		return nil
	}
	_, err = db.client.Indices.Create(ctx, opensearchapi.IndicesCreateReq{
		Index:      lastSuccessIndex,
		BodyReader: strings.NewReader(lastSuccessIndexConfig),
	})

	return err
}

func (db *Db) CreateIndex(ctx context.Context) error {

	_, err := db.client.Index.Exists(ctx, &opensearchapi.IndicesExistsReq{Indices: []string{index}})
	if err == nil {
		return nil
	}

	_, err = db.client.Indices.Create(ctx, opensearchapi.IndicesCreateReq{
		Index:      index,
		BodyReader: strings.NewReader(bankIndexConfig),
	})

	return err
}

func (db *Db) GetLastSuccessRun(ctx context.Context, id string) (*LastSuccessfullRunData, error) {
	resp, err := db.client.Doc.Get(ctx, opensearchapi.GetReq{
		Index: lastSuccessIndex,
		ID:    id,
	})
	if err != nil {
		return nil, err
	}
	var res LastSuccessfullRunData
	err = json.Unmarshal(resp.Source, &res)
	if err != nil {
		return nil, err
	}

	return &res, nil
}

func (db *Db) WriteLastSuccessRun(ctx context.Context, data LastSuccessfullRunDataSet) error {
	_, err := db.client.Doc.Index(ctx, opensearchapi.IndexReq{
		Index:  lastSuccessIndex,
		ID:     data.ID,
		Body:   opensearchutil.NewJSONReader(data.Data),
		Params: &opensearchapi.IndexParams{Refresh: "true"},
	})
	return err
}

func (db *Db) Write(ctx context.Context, data []DataSet) error {
	var bulkBody strings.Builder
	for _, d := range data {
		doc, err := json.Marshal(d.Data)
		if err != nil {
			return fmt.Errorf("unable to marshal Data: %w", err)
		}
		fmt.Fprintf(&bulkBody, "{\"index\":{\"_id\":%q}}\n%s\n", d.ID, doc)
	}
	_, err := db.client.Bulk(ctx, opensearchapi.BulkReq{
		Index:  index,
		Body:   strings.NewReader(bulkBody.String()),
		Params: &opensearchapi.BulkParams{Refresh: "true"},
	})
	if err != nil {
		return fmt.Errorf("unable to bulk data: %w", err)
	}
	return nil

}
