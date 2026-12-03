package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/plaenkler/fints"
	"github.com/urfave/cli/v3"
	"mohamed.attahri.com/jsonl"
)

type InputConfig struct {
	Blz                string   `json:"blz"`
	AccountID          string   `json:"account_id"`
	PIN                string   `json:"pin"`
	FetchAccountsIBANS []string `json:"fetch_accounts_ibans"`
}

type ConfigList []InputConfig

func main() {
	_ = godotenv.Load(".env") //nolint:errcheck // Ignore the file load error.

	ctx := context.Background()
	r := Runner{
		blzInfos: GetBlzInfos(),
	}

	app := &cli.Command{
		Usage: "batchfullload",

		Description: `To Create a script to fullload batches of ids `,
		Commands: []*cli.Command{
			&cli.Command{
				Name:   "fetch",
				Usage:  "to fill the opensearch with the transaction",
				Action: r.Fetch,
				Before: r.Before,
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:    "configfile",
						Sources: cli.EnvVars("CONNECTIONS"),
						Usage:   `looking for a jsonl file each line one bank {"blz":"123", "account_id":"online banking user", "pin":"online banking pin","fetch_accounts_ibans":["ibans at account which should be fetched"]}`,
					},

					&cli.StringFlag{
						Name:    "productID",
						Sources: cli.EnvVars("PRODUCTID"),
						Value:   "5A624F86A785F4024DD914404",
					},

					&cli.BoolFlag{
						Name:  "onlyShowAccounts",
						Usage: "only show accounts(ibans)",
					},
					&cli.StringSliceFlag{
						Name:    "db_addresses",
						Usage:   "connectionstrings to opensearch",
						Sources: cli.EnvVars("DB_ADDRESSES"),
						Value:   []string{"https://localhost:9200"},
					},
					&cli.StringFlag{
						Name:    "db_user",
						Sources: cli.EnvVars("DB_USER"),
						Usage:   "user to connect to db",
						Value:   "admin",
					},
					&cli.StringFlag{
						Name:    "db_password",
						Sources: cli.EnvVars("DB_USER", "OPENSEARCH_ADMIN_PASSWORD"),
						Usage:   "password to connect to db",
						Value:   "Admin_Default123!",
					},
				},
			},
			&cli.Command{
				Name: "blz",
				Action: func(ctx context.Context, c *cli.Command) error {

					fmt.Printf("%+v", *r.blzInfos[c.String("blz")])
					return nil
				},

				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:    "blz",
						Sources: cli.EnvVars("BLZ"),
					},
				},
			},
		},
	}
	if err := app.Run(ctx, os.Args); err != nil {
		fmt.Fprintf(os.Stderr, "an error occurred: %s\n", err)
		os.Exit(1)
	}

}

type Runner struct {
	blzInfos BlzInfos
	db       *Db
}

func (r *Runner) Before(ctx context.Context, cli *cli.Command) (context.Context, error) {
	db, err := NewDB(
		ctx,
		cli.StringSlice("db_addresses"),
		cli.String("db_user"),
		cli.String("db_password"),
	)
	if err != nil {
		return ctx, fmt.Errorf("unable to connect to db: %w", err)
	}
	r.db = db
	return ctx, err

}

func (r *Runner) Fetch(ctx context.Context, cli *cli.Command) error {
	list, err := r.getConfigList(cli)
	if err != nil {
		return err
	}

	for _, config := range list {
		blzinfo, ok := r.blzInfos[config.Blz]
		if !ok {
			return fmt.Errorf("unable to find info by blz: %s", config.Blz)
		}

		client := r.getHbciClient(cli.String("productID"), blzinfo, config)
		infos, err := client.Accounts()
		if err != nil {
			return fmt.Errorf("unable to get account: %w", err)
		}
		if cli.Bool("onlyShowAccounts") {
			for _, info := range infos {
				fmt.Println(info.IBAN)
			}
			return nil
		}

		for _, info := range infos {
			if slices.Contains(config.FetchAccountsIBANS, info.IBAN) {
				// yes fetch this iban data
				if err := r.fetchTransaction(ctx, info, client); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func (*Runner) getHbciClient(productID string, blzinfo *BlzInfo, config InputConfig) *fints.Client {
	client := fints.New(blzinfo.PinTanAddress, blzinfo.Blz, config.AccountID, config.PIN, productID)
	client.Approve = func(text string) {
		fmt.Fprintf(os.Stderr, "%s: %s\n", blzinfo.Name, text)
	}
	return client
}

func (r *Runner) fetchTransaction(ctx context.Context, info fints.Account, client *fints.Client) error {
	now := time.Now()
	lastSuccess, err := r.db.GetLastSuccessRun(ctx, info.IBAN)
	var from time.Time
	if err != nil {
		days := 200
		fmt.Printf("unable to get last success run think is initial run: last %d days \n", days)
		from = now.Add(-(time.Duration(days) * 24 * time.Hour))
	} else {
		from = lastSuccess.Date
	}
	fmt.Printf("Take data from %s to %s\n", from, now)

	transactions, err := client.Transactions(info, from, now)
	if err != nil {
		return fmt.Errorf("unable to get Transactions for %s: %w", info.IBAN, err)
	}
	data := make([]DataSet, 0, len(transactions))
	for _, transaction := range transactions {
		data = append(data, TransactionToDataSet(transaction, info.IBAN))
	}
	if len(data) > 0 {
		if err := r.db.Write(ctx, data); err != nil {
			return fmt.Errorf("unable to write: %w", err)
		}
	}

	if err := r.db.WriteLastSuccessRun(ctx, LastSuccessfullRunDataSet{
		ID: info.IBAN,
		Data: LastSuccessfullRunData{
			Date: now,
		},
	}); err != nil {
		return fmt.Errorf("unable to save LastSuccessRun: %w", err)
	}
	return nil
}

func (*Runner) getConfigList(cli *cli.Command) (ConfigList, error) {
	file, err := os.Open(cli.String("configfile"))
	if err != nil {
		return nil, fmt.Errorf("unable to open configfile: %w", err)
	}
	configFile := jsonl.NewScanner(file)
	list := make(ConfigList, 0)
	for configFile.Next() {
		line, err := configFile.Line()
		if err != nil {
			return nil, fmt.Errorf("unable to read line from configFile: %w", err)
		}
		if line.String() == "" || strings.HasPrefix(line.String(), "//") {
			continue
		}
		var tmp InputConfig

		err = line.Scan(&tmp)
		if err != nil {
			return nil, fmt.Errorf("unbale to scan: %w", err)
		}
		list = append(list, tmp)
	}
	return list, nil
}
