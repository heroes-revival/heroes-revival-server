package masters

import (
	"fmt"
	"strings"

	"revival/internal/tbl"
)

// Product is one row of the item shop, as the game shows it.
type Product struct {
	ID       int32
	Name     string
	Caption  string // the item's description
	ItemID   int32
	Quantity int32
	Price    int32 // in the premium currency ("coin")
	Image    int32
	Contents []Content // what a pack gives (ItemID and Quantity are -1)
}

// Field positions in shop_product.tbl and item.tbl (see docs/data-formats.md).
const (
	productName     = 0x04 // 202 bytes
	productItem     = 0xD0
	productQuantity = 0xD4
	productPrice    = 0xD8
	productDeleted  = 0xE0

	itemCaption     = 0xCE // 0x802 bytes
	itemCaptionSize = 0x802
)

// Content is one thing a pack gives: Type 1 a card, 2 an item.
type Content struct {
	Type, Object, Count int32
}

// ShopSpec is one product as the settings describe it. Item, Count and
// Price may be 0 (Price -1) to take them from the game's shop table.
type ShopSpec struct {
	ID          int32
	Item, Count int32
	Price       int32 // -1: the table's price
	Name        string
	Caption     string
	Image       int32
	Contents    []Content // a pack when not empty
}

// Field positions in card.tbl for names.
const (
	cardName     = 0xCC
	cardNameSize = 0x52
	itemName     = 0x04
	itemNameSize = 202
	itemImage    = 0x8E0
)

// BuildShop prepares the products of the settings. Products whose item or
// card is not in the game files are left out and listed in skipped. A
// product found in the game's shop table takes from it what the settings
// leave out; its picture is the item number, as the game showed it. New
// products use the item's own picture, and packs list their contents as
// the description.
func BuildShop(tables map[string][]byte, specs []ShopSpec) (out []Product, skipped []int32, err error) {
	read := func(name string, min int) (map[int32][]byte, error) {
		rows := map[int32][]byte{}
		raw, ok := tables[name]
		if !ok {
			return rows, nil
		}
		t, err := tbl.Read(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for _, r := range t.Rows {
			if len(r) >= min {
				rows[tbl.Int(r, 0)] = r
			}
		}
		return rows, nil
	}
	items, err := read("item.tbl", itemImage+4)
	if err != nil {
		return nil, nil, err
	}
	cards, err := read("card.tbl", cardName+cardNameSize)
	if err != nil {
		return nil, nil, err
	}
	table, err := read("shop_product.tbl", productDeleted+4)
	if err != nil {
		return nil, nil, err
	}
	out = []Product{}
	for _, s := range specs {
		p := Product{ID: s.ID, ItemID: s.Item, Quantity: s.Count, Price: s.Price, Name: s.Name, Caption: s.Caption, Image: s.Image}
		row, inTable := table[s.ID]
		if inTable {
			if p.Name == "" {
				p.Name = tbl.Text(row, productName, 202)
			}
			if p.Price < 0 {
				p.Price = tbl.Int(row, productPrice)
			}
		}
		if p.Price < 0 {
			return nil, nil, fmt.Errorf("shop product %d needs a price", s.ID)
		}
		if len(s.Contents) > 0 {
			p.ItemID, p.Quantity = -1, -1
			var parts []string
			missing := false
			for _, c := range s.Contents {
				var name string
				if c.Type == 1 {
					r, ok := cards[c.Object]
					missing = missing || (!ok && len(cards) > 0)
					if ok {
						name = tbl.Text(r, cardName, cardNameSize)
					}
				} else {
					r, ok := items[c.Object]
					missing = missing || (!ok && len(items) > 0)
					if ok {
						name = tbl.Text(r, itemName, itemNameSize)
						if p.Image == 0 {
							p.Image = tbl.Int(r, itemImage)
						}
					}
				}
				parts = append(parts, fmt.Sprintf("%d x %s", c.Count, name))
			}
			if missing {
				skipped = append(skipped, s.ID)
				continue
			}
			if p.Caption == "" {
				p.Caption = strings.Join(parts, ", ")
			}
			if p.Name == "" {
				p.Name = parts[0]
			}
			p.Contents = s.Contents
			out = append(out, p)
			continue
		}
		if p.ItemID == 0 && inTable {
			p.ItemID, p.Quantity = tbl.Int(row, productItem), tbl.Int(row, productQuantity)
		}
		if p.ItemID <= 0 || p.Quantity <= 0 {
			return nil, nil, fmt.Errorf("shop product %d needs an item and a count (or contents)", s.ID)
		}
		it, ok := items[p.ItemID]
		if !ok && len(items) > 0 {
			skipped = append(skipped, s.ID)
			continue
		}
		if ok {
			if p.Caption == "" {
				p.Caption = tbl.Text(it, itemCaption, itemCaptionSize)
			}
			if p.Name == "" {
				p.Name = tbl.Text(it, itemName, itemNameSize)
				if p.Quantity > 1 {
					p.Name += fmt.Sprintf(" x%d", p.Quantity)
				}
			}
		}
		if p.Image == 0 {
			p.Image = p.ItemID
			if !inTable && ok {
				p.Image = tbl.Int(it, itemImage)
			}
		}
		out = append(out, p)
	}
	return out, skipped, nil
}

// ItemIDs lists the item ids in item.tbl.
func ItemIDs(tables map[string][]byte) (map[int64]bool, error) {
	out := map[int64]bool{}
	raw, ok := tables["item.tbl"]
	if !ok {
		return out, nil
	}
	t, err := tbl.Read(raw)
	if err != nil {
		return nil, fmt.Errorf("item.tbl: %w", err)
	}
	for _, r := range t.Rows {
		out[int64(tbl.Int(r, 0))] = true
	}
	return out, nil
}
