package storesellers

import (
	"context"
	"encoding/json"
	"math"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct{ pool *pgxpool.Pool }

func NewPostgresRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// sellerBase isole les comptes qui possèdent au moins un produit, et applique
// les trois filtres de l'écran Laravel : nom, rôle et groupe.
const sellerBase = `FROM identity.accounts account
WHERE EXISTS(SELECT 1 FROM commerce.products product WHERE product.creator_account_id=account.id)
AND ($1='' OR account.display_name ILIKE '%'||$1||'%')
AND ($2='' OR EXISTS(SELECT 1 FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=account.id AND role.code=$2))
AND ($3='' OR EXISTS(SELECT 1 FROM identity.account_group_members link JOIN identity.account_groups value ON value.id=link.group_id WHERE link.account_id=account.id AND (value.id::text=$3 OR value.legacy_id::text=$3)))`

// Les montants proviennent de commerce.sales, en unités mineures, et ne
// comptent que les ventes de produits non remboursées — exactement ce que
// Laravel calculait en joignant sales et product_orders.
const sellerSelect = `SELECT account.id::text,account.legacy_id,account.display_name,account.status,account.banned,
COALESCE((SELECT jsonb_agg(DISTINCT role.code) FROM identity.account_roles link JOIN identity.roles role ON role.id=link.role_id WHERE link.account_id=account.id),'[]'::jsonb),
COALESCE((SELECT jsonb_agg(DISTINCT value.name) FROM identity.account_group_members link JOIN identity.account_groups value ON value.id=link.group_id WHERE link.account_id=account.id),'[]'::jsonb),
(SELECT count(*)::int FROM commerce.products value WHERE value.creator_account_id=account.id),
(SELECT count(*)::int FROM commerce.products value WHERE value.creator_account_id=account.id AND value.product_type='virtual'),
(SELECT count(*)::int FROM commerce.products value WHERE value.creator_account_id=account.id AND value.product_type='physical'),
(SELECT count(*)::int FROM commerce.products value WHERE value.creator_account_id=account.id AND value.status='active'),
(SELECT count(*)::int FROM commerce.order_fulfillments value WHERE value.seller_account_id=account.id AND value.status IN ('pending','processing')),
COALESCE((SELECT max(sale.currency) FROM commerce.sales sale WHERE sale.seller_account_id=account.id AND sale.item_kind='product'),''),
COALESCE((SELECT sum(sale.seller_net_minor) FROM commerce.sales sale WHERE sale.seller_account_id=account.id AND sale.item_kind='product' AND sale.status='active'),0)::bigint,
COALESCE((SELECT sum(sale.seller_net_minor) FROM commerce.sales sale WHERE sale.seller_account_id=account.id AND sale.item_kind='product' AND sale.status='active' AND sale.product_type_snapshot='virtual'),0)::bigint,
COALESCE((SELECT sum(sale.seller_net_minor) FROM commerce.sales sale WHERE sale.seller_account_id=account.id AND sale.item_kind='product' AND sale.status='active' AND sale.product_type_snapshot='physical'),0)::bigint,
COALESCE((SELECT sum(sale.seller_net_minor) FROM commerce.sales sale WHERE sale.seller_account_id=account.id AND sale.item_kind='product' AND sale.status='refunded'),0)::bigint,
(SELECT count(*)::int FROM commerce.sales sale WHERE sale.seller_account_id=account.id AND sale.item_kind='product' AND sale.status='active'),
(SELECT max(sale.sold_at) FROM commerce.sales sale WHERE sale.seller_account_id=account.id AND sale.item_kind='product'),
(SELECT min(value.created_at) FROM commerce.products value WHERE value.creator_account_id=account.id)
` + sellerBase

func (repository *PostgresRepository) List(ctx context.Context, query Query) (Page, error) {
	query = normalizeQuery(query)
	var total int
	if err := repository.pool.QueryRow(ctx, `SELECT count(*)::int `+sellerBase, query.Search, query.Role, query.Group).Scan(&total); err != nil {
		return Page{}, err
	}
	rows, err := repository.pool.Query(ctx, sellerSelect+` ORDER BY lower(account.display_name),account.id LIMIT $4 OFFSET $5`, query.Search, query.Role, query.Group, query.PerPage, (query.Page-1)*query.PerPage)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := make([]Seller, 0, query.PerPage)
	for rows.Next() {
		var item Seller
		var roles, groups []byte
		if err = rows.Scan(&item.PublicID, &item.LegacyID, &item.DisplayName, &item.Status, &item.Banned,
			&roles, &groups,
			&item.ProductsTotal, &item.VirtualProducts, &item.PhysicalProducts, &item.PublishedProducts,
			&item.PendingDeliveries, &item.Currency,
			&item.NetSalesMinor, &item.VirtualSalesMinor, &item.PhysicalSalesMinor, &item.RefundedSalesMinor,
			&item.SalesCount, &item.LastSaleAt, &item.FirstProductAt); err != nil {
			return Page{}, err
		}
		if err = json.Unmarshal(roles, &item.Roles); err != nil {
			return Page{}, err
		}
		if err = json.Unmarshal(groups, &item.Groups); err != nil {
			return Page{}, err
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return Page{}, err
	}
	summary, err := repository.summary(ctx)
	if err != nil {
		return Page{}, err
	}
	last := int(math.Ceil(float64(total) / float64(query.PerPage)))
	if last < 1 {
		last = 1
	}
	return Page{Items: items, Page: PageMetadata{CurrentPage: query.Page, LastPage: last, PerPage: query.PerPage, Total: total}, Summary: summary}, nil
}

func (repository *PostgresRepository) summary(ctx context.Context) (Summary, error) {
	var summary Summary
	err := repository.pool.QueryRow(ctx, `SELECT
(SELECT count(DISTINCT product.creator_account_id)::int FROM commerce.products product),
(SELECT count(*)::int FROM commerce.products),
(SELECT count(*)::int FROM commerce.order_fulfillments WHERE status IN ('pending','processing')),
COALESCE((SELECT sum(seller_net_minor) FROM commerce.sales WHERE item_kind='product' AND status='active'),0)::bigint,
COALESCE((SELECT sum(seller_net_minor) FROM commerce.sales WHERE item_kind='product' AND status='refunded'),0)::bigint`).
		Scan(&summary.Sellers, &summary.Products, &summary.PendingDeliveries, &summary.NetSalesMinor, &summary.RefundedSalesMinor)
	return summary, err
}

// Filters n'offre que les rôles et les groupes réellement portés par un
// vendeur : un filtre qui ne peut rien rendre n'a pas à être proposé.
func (repository *PostgresRepository) Filters(ctx context.Context) (Filters, error) {
	filters := Filters{Roles: make([]Option, 0, 8), Groups: make([]Option, 0, 8)}
	roleRows, err := repository.pool.Query(ctx, `SELECT role.code,count(DISTINCT link.account_id)::int
FROM identity.roles role
JOIN identity.account_roles link ON link.role_id=role.id
WHERE EXISTS(SELECT 1 FROM commerce.products product WHERE product.creator_account_id=link.account_id)
GROUP BY role.code ORDER BY role.code`)
	if err != nil {
		return filters, err
	}
	for roleRows.Next() {
		var option Option
		if err = roleRows.Scan(&option.Code, &option.Sellers); err != nil {
			roleRows.Close()
			return filters, err
		}
		option.Label = option.Code
		filters.Roles = append(filters.Roles, option)
	}
	if err = roleRows.Err(); err != nil {
		roleRows.Close()
		return filters, err
	}
	roleRows.Close()

	groupRows, err := repository.pool.Query(ctx, `SELECT value.id::text,value.name,count(DISTINCT link.account_id)::int
FROM identity.account_groups value
JOIN identity.account_group_members link ON link.group_id=value.id
WHERE EXISTS(SELECT 1 FROM commerce.products product WHERE product.creator_account_id=link.account_id)
GROUP BY value.id,value.name ORDER BY value.name`)
	if err != nil {
		return filters, err
	}
	defer groupRows.Close()
	for groupRows.Next() {
		var option Option
		if err = groupRows.Scan(&option.PublicID, &option.Code, &option.Sellers); err != nil {
			return filters, err
		}
		option.Label = option.Code
		filters.Groups = append(filters.Groups, option)
	}
	return filters, groupRows.Err()
}

func normalizeQuery(query Query) Query {
	query.Search = strings.TrimSpace(query.Search)
	query.Role = strings.TrimSpace(query.Role)
	query.Group = strings.TrimSpace(query.Group)
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PerPage < 1 || query.PerPage > 100 {
		query.PerPage = 12
	}
	return query
}
