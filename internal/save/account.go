package save

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"time"
)

// SchemaVersion is the current shape of Account. Bump it when a field changes
// meaning, and add a step to migrations in migrate.go.
const SchemaVersion = 1

// Account is everything the server remembers about the player.
//
// It is saved as plain, indented JSON so anyone can read it. New game systems
// add their own fields here as they are ported. Keep field names in
// snake_case and give each one a short comment.
type Account struct {
	Schema    int       `json:"schema"`
	PlayerID  int64     `json:"player_id"`  // a random local id; the game shows it as the user id
	CreatedAt time.Time `json:"created_at"` // when this save was started

	Name         string `json:"name"`          // the name chosen in the tutorial
	TutorialStep int64  `json:"tutorial_step"` // last tutorial step the game reported
	Level        int64  `json:"level"`
	Exp          int64  `json:"exp"`
	Bits         int64  `json:"bits"`  // the soft currency the game calls "gold"
	Coins        int64  `json:"coins"` // the premium currency the game calls "coin"; free here
	FriendPoints int64  `json:"friend_points"`

	Cards      []Card `json:"cards,omitempty"`        // every card the player owns
	NextCardID int64  `json:"next_card_id,omitempty"` // the id the next new card gets
	GiftTaken  bool   `json:"tutorial_gift_taken,omitempty"`
	Slots      int64  `json:"box_slots,omitempty"` // how many cards the player can keep; 0 means the starting number from the settings

	// Which team (0 to 4) is used for quests, PvP attack and PvP defence.
	QuestTeam      int64 `json:"quest_team,omitempty"`
	PvPTeam        int64 `json:"pvp_team,omitempty"`
	PvPDefenseTeam int64 `json:"pvp_defense_team,omitempty"`
	TeamsOpen      int64 `json:"teams_open,omitempty"` // how many of the five teams can be used; 0 means StartingTeams

	Items      []Item  `json:"items,omitempty"`       // item stock
	GiftsTaken []int64 `json:"gifts_taken,omitempty"` // presents from the settings already taken

	// The daily login calendar: the next day to give (1 to 30; 0 means 1),
	// how many times it went round, and the first date it may be given.
	DailyNext    int64  `json:"daily_next,omitempty"`
	DailyRounds  int64  `json:"daily_rounds,omitempty"`
	DailyFromDay string `json:"daily_from_day,omitempty"` // YYYY-MM-DD in the settings' time zone

	// Daily island battles whose rewards were won this week, and that week.
	IslandWeek    string  `json:"island_week,omitempty"` // like 2026-W51
	IslandRewards []int64 `json:"island_rewards,omitempty"`

	// BattlesStarted counts battles opened (not resent starts); it tells two
	// battles of the same area apart.
	BattlesStarted int64 `json:"battles_started,omitempty"`

	// Album lists the album places (book ids) of every card the player has
	// owned, ascending. The album never forgets a card that was sold.
	Album []int64 `json:"album,omitempty"`

	// Missions: those collected and what the server counts for them.
	Missions Missions `json:"missions"`

	// GearSpins lists every spin of the prize wheel, in order; the spin
	// number the game sends is its place in this list.
	GearSpins []GearSpin `json:"gear_spins,omitempty"`

	// Training holds the training slots: the card in each (0 = empty) and
	// when it started (Unix seconds).
	Training []TrainingSlot `json:"training,omitempty"`

	// Social holds the helpers on offer and the friends kept.
	Social Social `json:"social"`

	// PvP holds the arena season, the opponents offered and the prize box.
	PvP PvP `json:"pvp"`

	// Tower holds the tower progress and the battle in progress there.
	Tower   Tower   `json:"tower"`
	Cleared []Clear `json:"cleared,omitempty"` // battle areas won at least once
	Battle  *Battle `json:"battle,omitempty"`  // the battle in progress, if any

	// EnergyFullAt is when energy is back to full. Energy comes back one
	// point at a time, so the current amount is worked out from this.
	EnergyFullAt time.Time `json:"energy_full_at,omitempty"`

	// Receipts remembers the last answers to calls that change the save, so a
	// call the game sends twice (for example after a crash) is not paid twice.
	Receipts []Receipt `json:"receipts,omitempty"`
}

// Card is one owned card. CardID says which creature it is (a row of the
// game's card table); ID tells two copies of the same card apart.
type Card struct {
	ID          int64 `json:"id"`
	CardID      int64 `json:"card_id"`
	Level       int64 `json:"level"`
	Exp         int64 `json:"exp"`
	HP          int64 `json:"hp"`
	Attack      int64 `json:"attack"`
	Speed       int64 `json:"speed"`
	Defense     int64 `json:"defense"`
	Support     int64 `json:"support"`
	Price       int64 `json:"price"`
	LevelLimit  int64 `json:"level_limit"`
	ExceedPoint int64 `json:"exceed_point"`
	Locked      bool  `json:"locked,omitempty"`
	// Teams holds the card's place (1 to 5) in each of the five teams, or 0
	// when it is not in that team.
	Teams [5]int64 `json:"teams"`
}

// Item is a stack of one item.
type Item struct {
	ID    int64 `json:"id"`
	Count int64 `json:"count"`
}

// Clear records an area won at least once.
type Clear struct {
	Quest int64 `json:"quest"`
	Area  int64 `json:"area"`
}

// Battle is a battle the game started and has not finished yet. The end of
// a battle is only accepted for the battle that was started.
type Battle struct {
	Quest   int64     `json:"quest"`
	Area    int64     `json:"area"`
	Team    int64     `json:"team"`    // 0 to 4
	Enemies []int64   `json:"enemies"` // the lineup the game picked
	Auto    AutoFlags `json:"auto"`
	Started time.Time `json:"started"`
	Helper  *Friend   `json:"helper,omitempty"` // who lent a leader, as at the start
	Friend  bool      `json:"friend,omitempty"` // whether the helper was a friend then
}

// PvP is the arena: this week's season and the prize box.
type PvP struct {
	Week        string        `json:"week,omitempty"` // the season, like 2026-W51
	Points      int64         `json:"points,omitempty"`
	Best        int64         `json:"best,omitempty"`      // the most points this season
	Offered     []PvPOpponent `json:"offered,omitempty"`   // the opponents on show
	Standings   []PvPOpponent `json:"standings,omitempty"` // the others on this season's leaderboard
	Played      []int64       `json:"played,omitempty"`    // opponents already fought this season
	Lists       int64         `json:"lists,omitempty"`     // opponent lists made, ever
	RefreshedAt int64         `json:"refreshed_at,omitempty"`
	Match       *PvPMatch     `json:"match,omitempty"` // the fight in progress
	Prizes      []PvPPrize    `json:"prizes,omitempty"`
	NextID      int64         `json:"next_id,omitempty"` // ids given to opponents and prizes
}

// PvPOpponent is a made player in the arena with its points.
type PvPOpponent struct {
	Points int64  `json:"points"`
	Player Friend `json:"player"`
}

// PvPMatch is an arena or friendly fight in progress.
type PvPMatch struct {
	Opponent PvPOpponent `json:"opponent"`
	Friendly bool        `json:"friendly,omitempty"`
}

// PvPPrize is one prize in the arena's prize box.
type PvPPrize struct {
	ID       int64  `json:"id"`
	Week     string `json:"week"`
	Mark     int64  `json:"mark"` // the points reached
	Type     int64  `json:"type"` // the game's reward type: 1 card, 2 item, 3 Bits, 4 friend points, 7 premium
	Object   int64  `json:"object"`
	Count    int64  `json:"count"`
	Inserted string `json:"inserted"`
	Taken    bool   `json:"taken,omitempty"`
}

// Social is the helpers offered by the last search and the friends kept.
type Social struct {
	Searches   int64    `json:"searches,omitempty"` // how many helper lists were made
	Offered    []Friend `json:"offered,omitempty"`
	Excluded   []int64  `json:"excluded,omitempty"` // left out by the game in the last search
	Friends    []Friend `json:"friends,omitempty"`
	LastHelper *Friend  `json:"last_helper,omitempty"` // the helper of the last battle won
}

// Friend is a computer-made player. The first card of its team leads.
type Friend struct {
	ID    int64        `json:"id"`
	Name  string       `json:"name"`
	Level int64        `json:"level"`
	Team  []FriendCard `json:"team"`
}

// FriendCard is one card of a computer-made player's team.
type FriendCard struct {
	CardID     int64 `json:"card_id"`
	Level      int64 `json:"level"`
	Exp        int64 `json:"exp"`
	HP         int64 `json:"hp"`
	Attack     int64 `json:"attack"`
	Speed      int64 `json:"speed"`
	Defense    int64 `json:"defense"`
	Support    int64 `json:"support"`
	LevelLimit int64 `json:"level_limit"`
}

// AutoFlags are the game's auto battle switches for one battle: whether it
// was offered and whether the player used it (then the game skips the fight
// and works out the drops itself).
type AutoFlags struct {
	Available int64 `json:"available,omitempty"`
	Used      int64 `json:"used,omitempty"`
}

// AddItems adds to the item stock.
func (a *Account) AddItems(id, count int64) {
	for i := range a.Items {
		if a.Items[i].ID == id {
			a.Items[i].Count += count
			return
		}
	}
	a.Items = append(a.Items, Item{ID: id, Count: count})
}

// HasCleared says whether an area was won before.
func (a *Account) HasCleared(area int64) bool {
	for _, c := range a.Cleared {
		if c.Area == area {
			return true
		}
	}
	return false
}

// FirstCardID is the id of the first card a player gets.
const FirstCardID = 10001

// AddCard gives the card a new id and adds it to the account.
func (a *Account) AddCard(c Card) Card {
	if a.NextCardID < FirstCardID {
		a.NextCardID = FirstCardID
	}
	c.ID = a.NextCardID
	a.NextCardID++
	a.Cards = append(a.Cards, c)
	return c
}

// Receipt is a remembered answer. Key identifies the call (see game.receiptKey).
type Receipt struct {
	Key    string          `json:"key"`
	At     time.Time       `json:"at"`
	Answer json.RawMessage `json:"answer"` // the exact JSON body that was sent
}

// MaxReceipts is how many receipts are kept. Old ones are dropped first.
const MaxReceipts = 50

// NewAccount starts a fresh save.
func NewAccount(now time.Time) *Account {
	var b [8]byte
	_, _ = rand.Read(b[:])
	// Keep the id positive and in the range the game's 32-bit fields can show.
	id := int64(binary.BigEndian.Uint32(b[:4])%900000000) + 100000000
	return &Account{
		Schema:    SchemaVersion,
		PlayerID:  id,
		CreatedAt: now.UTC(),
		Level:     1,
	}
}

// FindReceipt returns a remembered answer for key, if any.
func (a *Account) FindReceipt(key string) ([]byte, bool) {
	for i := len(a.Receipts) - 1; i >= 0; i-- {
		if a.Receipts[i].Key == key {
			return a.Receipts[i].Answer, true
		}
	}
	return nil, false
}

// AddReceipt remembers an answer and forgets the oldest ones past MaxReceipts.
func (a *Account) AddReceipt(key string, at time.Time, answer []byte) {
	a.Receipts = append(a.Receipts, Receipt{Key: key, At: at.UTC(), Answer: answer})
	if extra := len(a.Receipts) - MaxReceipts; extra > 0 {
		a.Receipts = append([]Receipt(nil), a.Receipts[extra:]...)
	}
}

// StartingTeams is how many teams a player can use at first (the game's own
// default), and MaxTeams how many exist.
const (
	StartingTeams = 3
	MaxTeams      = 5
)

// OpenTeams is how many teams the player can use.
func (a *Account) OpenTeams() int64 {
	if a.TeamsOpen <= 0 {
		return StartingTeams
	}
	return min(a.TeamsOpen, MaxTeams)
}

// InAnyTeam says whether a card has a place in some team.
func (c Card) InAnyTeam() bool {
	for _, p := range c.Teams {
		if p > 0 {
			return true
		}
	}
	return false
}

// Missions holds the mission counters.
type Missions struct {
	Collected       []int64         `json:"collected,omitempty"`
	HardDrivesUsed  int64           `json:"hard_drives_used,omitempty"`
	PremiumEggCards int64           `json:"premium_egg_cards,omitempty"`
	RarityWins      map[int64]int64 `json:"rarity_wins,omitempty"` // card rarity -> battles won with 5 different cards of it
	// Daily island: the day being counted, the battles won that day per
	// quest, whether the day already counted, and the days counted.
	IslandDay     string            `json:"island_day,omitempty"`
	IslandWon     map[int64][]int64 `json:"island_won,omitempty"`
	IslandCounted bool              `json:"island_counted,omitempty"`
	IslandDays    int64             `json:"island_days,omitempty"`
}

// GearSpin is one spin of the prize wheel.
type GearSpin struct {
	At    time.Time `json:"at"`
	Prize int64     `json:"prize"`          // the slot won, from 1
	Paid  int64     `json:"paid,omitempty"` // Bits paid; 0 for the free spin
}

// TrainingSlot is one slot of the training zone.
type TrainingSlot struct {
	Card  int64 `json:"card,omitempty"`
	Since int64 `json:"since,omitempty"`
}

// InTraining says whether a card is in a training slot.
func (a *Account) InTraining(id int64) bool {
	for _, s := range a.Training {
		if s.Card == id && id != 0 {
			return true
		}
	}
	return false
}

// Tower is the tower progress. Battles are numbered from 0, four per tier.
type Tower struct {
	MaxBattle   int64        `json:"max_battle,omitempty"`   // furthest battle reached
	ClearedTier int64        `json:"cleared_tier,omitempty"` // highest tier finished
	PaidTier    int64        `json:"paid_tier,omitempty"`    // highest tier whose prize was paid
	Battle      *TowerBattle `json:"battle,omitempty"`       // the battle in progress
}

// TowerBattle is a tower battle in progress: its number, team and the
// enemies of each round (the last round holds the bosses).
type TowerBattle struct {
	Number int64     `json:"number"`
	Team   int64     `json:"team"`
	Cards  []int64   `json:"cards"`
	Rounds [][]int64 `json:"rounds"`
}
