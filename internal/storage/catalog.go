package storage

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/Lerrmar/Home_Bills/internal/domain"
	"modernc.org/sqlite"
)

// Catalog returns a consistent snapshot including archived records.
func (s *Store) Catalog(ctx context.Context) (domain.Catalog, error) {
	c := domain.Catalog{Properties: []domain.Property{}, Providers: []domain.Provider{}, Accounts: []domain.Account{}}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return c, err
	}
	defer tx.Rollback()
	c, err = readCatalog(ctx, tx)
	if err != nil {
		return c, err
	}
	return c, tx.Commit()
}
func readCatalog(ctx context.Context, tx *sql.Tx) (domain.Catalog, error) {
	c := domain.Catalog{Properties: []domain.Property{}, Providers: []domain.Provider{}, Accounts: []domain.Account{}}
	var err error
	if err = readRows(ctx, tx, "SELECT id,name,address,area,active,merged_into FROM properties ORDER BY name,id", func(r *sql.Rows) error {
		var p domain.Property
		if e := r.Scan(&p.ID, &p.Name, &p.Address, &p.Area, &p.Active, &p.MergedInto); e != nil {
			return e
		}
		p.Aliases = []string{}
		c.Properties = append(c.Properties, p)
		return nil
	}); err != nil {
		return c, err
	}
	if err = readRows(ctx, tx, "SELECT property_id,address FROM property_aliases ORDER BY address", func(r *sql.Rows) error {
		var id int64
		var address string
		if e := r.Scan(&id, &address); e != nil {
			return e
		}
		for i := range c.Properties {
			if c.Properties[i].ID == id {
				c.Properties[i].Aliases = append(c.Properties[i].Aliases, address)
			}
		}
		return nil
	}); err != nil {
		return c, err
	}
	if err = readRows(ctx, tx, "SELECT id,coalesce(code,''),name,website,active FROM providers ORDER BY id", func(r *sql.Rows) error {
		var p domain.Provider
		if e := r.Scan(&p.ID, &p.Code, &p.Name, &p.Website, &p.Active); e != nil {
			return e
		}
		c.Providers = append(c.Providers, p)
		return nil
	}); err != nil {
		return c, err
	}
	if err = readRows(ctx, tx, "SELECT id,property_id,provider_id,external_account_number,namespace,label,active FROM accounts ORDER BY property_id,provider_id,id", func(r *sql.Rows) error {
		var a domain.Account
		if e := r.Scan(&a.ID, &a.PropertyID, &a.ProviderID, &a.Number, &a.Namespace, &a.Label, &a.Active); e != nil {
			return e
		}
		c.Accounts = append(c.Accounts, a)
		return nil
	}); err != nil {
		return c, err
	}
	return c, nil
}

func readRows(ctx context.Context, tx *sql.Tx, q string, scan func(*sql.Rows) error) error {
	rows, err := tx.QueryContext(ctx, q)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err = scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func resultID(res sql.Result, err error, id int64) (int64, error) {
	if err != nil {
		var se *sqlite.Error
		if errors.As(err, &se) && se.Code() == 2067 {
			return 0, domain.ErrDuplicate
		}
		return 0, err
	}
	if id == 0 {
		return res.LastInsertId()
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n != 1 {
		return 0, domain.ErrNotFound
	}
	return id, nil
}

func (s *Store) SaveProperty(ctx context.Context, p domain.Property) (int64, error) {
	if err := p.Normalize(); err != nil {
		return 0, err
	}
	if p.ID == 0 {
		res, err := s.db.ExecContext(ctx, "INSERT INTO properties(name,address,area,active) VALUES(?,?,?,?)", p.Name, p.Address, p.Area, p.Active)
		return resultID(res, err, 0)
	}
	res, err := s.db.ExecContext(ctx, "UPDATE properties SET name=?,address=?,area=?,active=? WHERE id=? AND merged_into IS NULL", p.Name, p.Address, p.Area, p.Active, p.ID)
	return resultID(res, err, p.ID)
}

func (s *Store) SaveProvider(ctx context.Context, p domain.Provider) (int64, error) {
	if err := p.Normalize(); err != nil {
		return 0, err
	}
	key := strings.ToLower(p.Name)
	if p.ID == 0 {
		res, err := s.db.ExecContext(ctx, "INSERT INTO providers(name,name_key,website,active) VALUES(?,?,?,?)", p.Name, key, p.Website, p.Active)
		return resultID(res, err, 0)
	}
	// The stable parser code is assigned by migrations only, never by UI.
	res, err := s.db.ExecContext(ctx, "UPDATE providers SET name=?,name_key=?,website=?,active=? WHERE id=?", p.Name, key, p.Website, p.Active, p.ID)
	return resultID(res, err, p.ID)
}

func (s *Store) SaveAccount(ctx context.Context, a domain.Account) (int64, error) {
	if err := a.Normalize(); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var pa, pr bool
	if err = tx.QueryRowContext(ctx, "SELECT active FROM properties WHERE id=?", a.PropertyID).Scan(&pa); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, domain.ErrNotFound
		}
		return 0, err
	}
	if err = tx.QueryRowContext(ctx, "SELECT active FROM providers WHERE id=?", a.ProviderID).Scan(&pr); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, domain.ErrNotFound
		}
		return 0, err
	}
	// Archiving a parent hides existing accounts, without modifying their own flag.
	// Existing links can be retained while editing, but never activate or create a
	// link to an archived parent.
	if !pa || !pr {
		if a.ID == 0 {
			return 0, domain.ErrInactiveParent
		}
		var old domain.Account
		err = tx.QueryRowContext(ctx, "SELECT property_id,provider_id,active FROM accounts WHERE id=?", a.ID).Scan(&old.PropertyID, &old.ProviderID, &old.Active)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, domain.ErrNotFound
		}
		if err != nil {
			return 0, err
		}
		if old.PropertyID != a.PropertyID || old.ProviderID != a.ProviderID || (a.Active && !old.Active) {
			return 0, domain.ErrInactiveParent
		}
	}
	if a.ID != 0 {
		var count int
		if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM payments p JOIN accounts a ON p.account_id=a.id WHERE a.id=? AND (a.property_id<>? OR a.provider_id<>? OR a.external_account_number<>? OR a.namespace<>?)", a.ID, a.PropertyID, a.ProviderID, a.Number, a.Namespace).Scan(&count); err != nil {
			return 0, err
		}
		if count > 0 {
			return 0, domain.ErrAccountHasPayments
		}
		if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM documents d JOIN accounts old ON old.id=d.account_id WHERE old.id=? AND (old.property_id<>? OR (d.confirmed=1 AND (old.provider_id<>? OR old.external_account_number<>? OR old.namespace<>?)))", a.ID, a.PropertyID, a.ProviderID, a.Number, a.Namespace).Scan(&count); err != nil {
			return 0, err
		}
		if count > 0 {
			return 0, domain.ErrAccountHasDocuments
		}
	}
	key := strings.ToLower(a.Namespace)
	var res sql.Result
	if a.ID == 0 {
		res, err = tx.ExecContext(ctx, "INSERT INTO accounts(property_id,provider_id,external_account_number,namespace,namespace_key,label,active) VALUES(?,?,?,?,?,?,?)", a.PropertyID, a.ProviderID, a.Number, a.Namespace, key, a.Label, a.Active)
	} else {
		res, err = tx.ExecContext(ctx, "UPDATE accounts SET property_id=?,provider_id=?,external_account_number=?,namespace=?,namespace_key=?,label=?,active=? WHERE id=?", a.PropertyID, a.ProviderID, a.Number, a.Namespace, key, a.Label, a.Active, a.ID)
	}
	id, err := resultID(res, err, a.ID)
	if err != nil {
		return 0, err
	}
	return id, tx.Commit()
}
