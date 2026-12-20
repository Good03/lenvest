package tinvest

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"fmt"
	"strings"

	pb "github.com/russianinvestments/invest-api-go-sdk/proto"
	"github.com/shopspring/decimal"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"lenvest/internal/domain"
)

const (
	productionEndpoint = "invest-public-api.tbank.ru:443"
	sandboxEndpoint    = "sandbox-invest-public-api.tbank.ru:443"
)

//go:embed russian_trusted_root_ca.pem
var tinvestRootCA []byte

type Broker struct {
	conn         *grpc.ClientConn
	token        string
	getAccounts  func(context.Context, *pb.GetAccountsRequest, ...grpc.CallOption) (*pb.GetAccountsResponse, error)
	getPortfolio func(context.Context, *pb.PortfolioRequest, ...grpc.CallOption) (*pb.PortfolioResponse, error)
}

func New(token string, sandbox bool) (*Broker, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, fmt.Errorf("set TINVEST_TOKEN to a T-Investments read-only API token")
	}
	endpoint := productionEndpoint
	if sandbox {
		endpoint = sandboxEndpoint
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(tinvestRootCA) {
		return nil, fmt.Errorf("load T-Investments root certificate")
	}
	conn, err := grpc.NewClient(endpoint, grpc.WithTransportCredentials(
		credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}),
	))
	if err != nil {
		return nil, fmt.Errorf("initialize T-Investments gRPC client: %w", err)
	}
	b := &Broker{conn: conn, token: token}
	if sandbox {
		client := pb.NewSandboxServiceClient(conn)
		b.getAccounts = client.GetSandboxAccounts
		b.getPortfolio = client.GetSandboxPortfolio
	} else {
		b.getAccounts = pb.NewUsersServiceClient(conn).GetAccounts
		b.getPortfolio = pb.NewOperationsServiceClient(conn).GetPortfolio
	}
	return b, nil
}

func (*Broker) Name() string { return "T-Investments" }

func (b *Broker) GetAccounts(ctx context.Context) ([]domain.Account, error) {
	response, err := b.getAccounts(b.authorize(ctx), &pb.GetAccountsRequest{})
	if err != nil {
		return nil, fmt.Errorf("gRPC %s", status.Code(err))
	}
	var accounts []domain.Account
	for _, item := range response.GetAccounts() {
		if item.GetStatus() != pb.AccountStatus_ACCOUNT_STATUS_OPEN || item.GetId() == "" {
			continue
		}
		if item.GetAccessLevel() == pb.AccessLevel_ACCOUNT_ACCESS_LEVEL_NO_ACCESS {
			continue
		}
		accounts = append(accounts, domain.Account{ID: item.GetId(), Name: item.GetName()})
	}
	return accounts, nil
}

func (b *Broker) GetPortfolio(ctx context.Context, account domain.Account) (domain.Portfolio, error) {
	response, err := b.getPortfolio(b.authorize(ctx), &pb.PortfolioRequest{AccountId: account.ID})
	if err != nil {
		return domain.Portfolio{}, fmt.Errorf("gRPC %s", status.Code(err))
	}
	return mapPortfolio(response), nil
}

func mapPortfolio(response *pb.PortfolioResponse) domain.Portfolio {
	portfolio := domain.Portfolio{Total: money(response.GetTotalAmountPortfolio())}
	for _, item := range response.GetPositions() {
		if item.GetQuantity() == nil {
			continue
		}
		id := item.GetInstrumentUid()
		if id == "" {
			id = item.GetFigi()
		}
		kind := strings.ToLower(item.GetInstrumentType())
		position := domain.Position{
			InstrumentID: id,
			Symbol:       item.GetTicker(),
			Quantity:     decimalValue(item.GetQuantity().GetUnits(), item.GetQuantity().GetNano()),
			Price:        money(item.GetCurrentPrice()),
			Equity:       kind == "share" || kind == "etf",
		}
		if position.Equity {
			position.AveragePrice = money(item.GetAveragePositionPrice())
		}
		if yield := item.GetExpectedYield(); position.Equity && yield != nil {
			currency := position.Price
			if currency == nil {
				currency = money(item.GetAveragePositionPrice())
			}
			if currency != nil {
				position.UnrealizedPL = &domain.Money{
					Amount: decimalValue(yield.GetUnits(), yield.GetNano()), Currency: currency.Currency,
				}
			}
		}
		portfolio.Positions = append(portfolio.Positions, position)
	}
	return portfolio
}

func (b *Broker) authorize(ctx context.Context) context.Context {
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer "+b.token)
}

func (b *Broker) Close() error { return b.conn.Close() }

func money(value *pb.MoneyValue) *domain.Money {
	currency := strings.ToUpper(strings.TrimSpace(value.GetCurrency()))
	if currency == "" {
		return nil
	}
	return &domain.Money{Amount: decimalValue(value.GetUnits(), value.GetNano()), Currency: currency}
}

func decimalValue(units int64, nanos int32) decimal.Decimal {
	return decimal.NewFromInt(units).Add(decimal.New(int64(nanos), -9))
}
