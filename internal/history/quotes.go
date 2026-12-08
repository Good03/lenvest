package history

import (
	"crypto/sha256"
	"fmt"

	"lenvest/internal/domain"
)

type Quote struct {
	Key   string
	Price domain.Money
}

func QuoteKey(account domain.AccountPortfolio, position domain.Position) string {
	// Keep broker accounts separate without storing account IDs in quote history.
	identity := fmt.Sprintf("%q/%q/%q", account.Broker, account.Account.ID, position.InstrumentID)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(identity)))
}
