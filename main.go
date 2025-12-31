package main

import (
	"fmt"
	"image/color"
	"log"
	"math"
	"math/rand"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Screen dimensions
const (
	screenWidth  = 800
	screenHeight = 600
	uiWidth      = 150
)

// Colors
var (
	colBackground = color.RGBA{30, 100, 30, 255}   // Grass Green
	colTankP      = color.RGBA{0, 0, 150, 255}     // Blue (Player Tank)
	colSoldierP   = color.RGBA{0, 150, 150, 255}   // Cyan (Player Soldier)
	colTankE      = color.RGBA{150, 0, 0, 255}     // Red (Enemy Tank)
	colSoldierE   = color.RGBA{150, 100, 0, 255}   // Orange (Enemy Soldier)
	colSelected   = color.RGBA{0, 255, 0, 255}     // Green selection ring
	colSelectBox  = color.RGBA{255, 255, 255, 128} // White selection box
	colUIBg       = color.RGBA{50, 50, 50, 255}    // Dark Grey UI
	colProjectile = color.RGBA{255, 255, 0, 255}   // Yellow Bullet
)

// UnitType defines unit stats
type UnitType int

const (
	TypeTank UnitType = iota
	TypeSoldier
)

type Faction int

const (
	FactionPlayer Faction = iota
	FactionEnemy
)

// Unit represents a game entity
type Unit struct {
	ID               int
	X, Y             float64
	TargetX, TargetY float64
	Speed            float64
	Radius           float64
	Type             UnitType
	Faction          Faction
	Selected         bool
	Moving           bool

	// Combat stats
	Health        float64
	MaxHealth     float64
	Damage        float64
	Range         float64
	Cooldown      int // Frames
	CooldownTimer int
	TargetUnit    *Unit
}

type Projectile struct {
	X, Y   float64
	Target *Unit
	Speed  float64
	Damage float64
	Active bool
}

// Game represents the main game state
type Game struct {
	units          []*Unit
	projectiles    []*Projectile
	selectionStart Xy
	selectionEnd   Xy
	isSelecting    bool

	// Game State
	money         int
	enemyTimer    int
	waveCount     int
	unitIDCounter int
}

type Xy struct {
	X, Y float64
}

func NewGame() *Game {
	g := &Game{
		units:       []*Unit{},
		projectiles: []*Projectile{},
		money:       2000,
	}

	// Initial Player Units
	g.spawnUnit(FactionPlayer, TypeTank, 100, 300)
	g.spawnUnit(FactionPlayer, TypeSoldier, 150, 300)
	g.spawnUnit(FactionPlayer, TypeSoldier, 150, 320)

	return g
}

func (g *Game) spawnUnit(faction Faction, uType UnitType, x, y float64) {
	g.unitIDCounter++
	u := &Unit{
		ID:      g.unitIDCounter,
		X:       x,
		Y:       y,
		TargetX: x,
		TargetY: y,
		Faction: faction,
		Type:    uType,
		Moving:  false,
	}

	if uType == TypeTank {
		u.Speed = 1.5
		u.Radius = 15
		u.MaxHealth = 100
		u.Health = 100
		u.Damage = 20
		u.Range = 150
		u.Cooldown = 60 // 1 sec at 60FPS
	} else {
		u.Speed = 2.5
		u.Radius = 6
		u.MaxHealth = 30
		u.Health = 30
		u.Damage = 5
		u.Range = 100
		u.Cooldown = 20 // 0.3 sec
	}

	g.units = append(g.units, u)
}

func (g *Game) Update() error {
	mx, my := ebiten.CursorPosition()

	// UI Interaction (Simple click check)
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		if mx > screenWidth-uiWidth {
			// Clicked UI
			if my > 50 && my < 90 { // Tank Button
				if g.money >= 500 {
					g.money -= 500
					g.spawnUnit(FactionPlayer, TypeTank, 100, 300)
				}
			} else if my > 100 && my < 140 { // Soldier Button
				if g.money >= 100 {
					g.money -= 100
					g.spawnUnit(FactionPlayer, TypeSoldier, 120, 320)
				}
			}
			return nil
		}
	}

	// Handle Selection
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && mx < screenWidth-uiWidth {
		g.isSelecting = true
		g.selectionStart = Xy{float64(mx), float64(my)}
		g.selectionEnd = Xy{float64(mx), float64(my)}

		if !ebiten.IsKeyPressed(ebiten.KeyShift) {
			for _, u := range g.units {
				if u.Faction == FactionPlayer {
					u.Selected = false
				}
			}
		}
	}

	if g.isSelecting {
		g.selectionEnd = Xy{float64(mx), float64(my)}
		if inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) {
			g.isSelecting = false
			g.selectUnitsInBox()
		}
	}

	// Handle Right Click (Move)
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) && mx < screenWidth-uiWidth {
		g.issueMoveCommand(float64(mx), float64(my))
	}

	// Update Units & Combat
	g.updateUnits()
	g.updateProjectiles()
	g.cleanup()

	// Enemy Spawner (Wave Logic)
	g.enemyTimer++
	if g.enemyTimer > 600 { // Every 10 seconds
		g.enemyTimer = 0
		g.waveCount++

		// Spawn wave
		spawnCount := 1 + g.waveCount/2
		for i := 0; i < spawnCount; i++ {
			x := screenWidth - 50.0
			y := float64(100 + rand.Intn(400))
			g.spawnUnit(FactionEnemy, TypeTank, x, y)
			g.spawnUnit(FactionEnemy, TypeSoldier, x+20, y+20)
		}

		// Order enemies to attack player base
		for _, u := range g.units {
			if u.Faction == FactionEnemy {
				u.TargetX = 100
				u.TargetY = 300
				u.Moving = true
			}
		}
	}

	// Passive Income
	if g.enemyTimer%60 == 0 {
		g.money += 10
	}

	return nil
}

func (g *Game) updateUnits() {
	for _, u := range g.units {
		// Movement
		if u.Moving {
			dx := u.TargetX - u.X
			dy := u.TargetY - u.Y
			dist := math.Sqrt(dx*dx + dy*dy)

			if dist < u.Speed {
				u.X = u.TargetX
				u.Y = u.TargetY
				u.Moving = false
			} else {
				u.X += (dx / dist) * u.Speed
				u.Y += (dy / dist) * u.Speed
			}
		}

		// Auto Attack
		if u.CooldownTimer > 0 {
			u.CooldownTimer--
		}

		// Find Target if none or dead
		if u.TargetUnit == nil || u.TargetUnit.Health <= 0 {
			u.TargetUnit = g.findNearestEnemy(u)
		}

		// Attack Logic
		if u.TargetUnit != nil && u.CooldownTimer == 0 {
			dist := distance(u.X, u.Y, u.TargetUnit.X, u.TargetUnit.Y)
			if dist <= u.Range {
				// Stop to shoot
				u.Moving = false

				// Fire Projectile
				g.projectiles = append(g.projectiles, &Projectile{
					X:      u.X,
					Y:      u.Y,
					Target: u.TargetUnit,
					Speed:  8.0,
					Damage: u.Damage,
					Active: true,
				})
				u.CooldownTimer = u.Cooldown
			} else if !u.Moving && u.Faction == FactionEnemy {
				// AI Chase
				u.TargetX = u.TargetUnit.X
				u.TargetY = u.TargetUnit.Y
				u.Moving = true
			}
		}
	}
}

func (g *Game) updateProjectiles() {
	for _, p := range g.projectiles {
		if !p.Active || p.Target == nil {
			p.Active = false
			continue
		}

		dx := p.Target.X - p.X
		dy := p.Target.Y - p.Y
		dist := math.Sqrt(dx*dx + dy*dy)

		if dist < p.Speed {
			p.X = p.Target.X
			p.Y = p.Target.Y
			p.Target.Health -= p.Damage
			p.Active = false
		} else {
			p.X += (dx / dist) * p.Speed
			p.Y += (dy / dist) * p.Speed
		}
	}
}

func (g *Game) cleanup() {
	// Remove dead units
	liveUnits := []*Unit{}
	for _, u := range g.units {
		if u.Health > 0 {
			liveUnits = append(liveUnits, u)
		}
	}
	g.units = liveUnits

	// Remove inactive projectiles
	liveProj := []*Projectile{}
	for _, p := range g.projectiles {
		if p.Active {
			liveProj = append(liveProj, p)
		}
	}
	g.projectiles = liveProj
}

func (g *Game) findNearestEnemy(u *Unit) *Unit {
	var nearest *Unit
	minDist := 9999.0

	for _, other := range g.units {
		if u.Faction != other.Faction && other.Health > 0 {
			d := distance(u.X, u.Y, other.X, other.Y)
			if d < minDist {
				minDist = d
				nearest = other
			}
		}
	}
	// Only target if within reasonable search range (e.g., 300)
	if minDist < 300 {
		return nearest
	}
	return nil
}

func distance(x1, y1, x2, y2 float64) float64 {
	return math.Sqrt((x2-x1)*(x2-x1) + (y2-y1)*(y2-y1))
}

func (g *Game) selectUnitsInBox() {
	x1 := math.Min(g.selectionStart.X, g.selectionEnd.X)
	y1 := math.Min(g.selectionStart.Y, g.selectionEnd.Y)
	x2 := math.Max(g.selectionStart.X, g.selectionEnd.X)
	y2 := math.Max(g.selectionStart.Y, g.selectionEnd.Y)

	isClick := (x2-x1) < 5 && (y2-y1) < 5

	for _, u := range g.units {
		if u.Faction != FactionPlayer {
			continue
		}
		if isClick {
			dx := u.X - g.selectionStart.X
			dy := u.Y - g.selectionStart.Y
			if math.Sqrt(dx*dx+dy*dy) < u.Radius+5 {
				u.Selected = true
			}
		} else {
			if u.X >= x1 && u.X <= x2 && u.Y >= y1 && u.Y <= y2 {
				u.Selected = true
			}
		}
	}
}

func (g *Game) issueMoveCommand(targetX, targetY float64) {
	selectedCount := 0
	for _, u := range g.units {
		if u.Selected {
			selectedCount++
		}
	}
	if selectedCount == 0 {
		return
	}

	cols := int(math.Ceil(math.Sqrt(float64(selectedCount))))
	i := 0
	spacing := 30.0

	for _, u := range g.units {
		if u.Selected {
			row := i / cols
			col := i % cols

			offsetX := float64(col) * spacing
			offsetY := float64(row) * spacing

			formationCenterX := float64(cols-1) * spacing / 2
			formationCenterY := float64(selectedCount/cols) * spacing / 2

			u.TargetX = targetX + offsetX - formationCenterX
			u.TargetY = targetY + offsetY - formationCenterY
			u.Moving = true
			u.TargetUnit = nil // Cancel attack target on manual move
			i++
		}
	}
}

func (g *Game) Draw(screen *ebiten.Image) {
	// Draw Background
	screen.Fill(colBackground)

	// Draw Units
	for _, u := range g.units {
		// Selection Circle
		if u.Selected {
			vector.StrokeCircle(screen, float32(u.X), float32(u.Y), float32(u.Radius+4), 2, colSelected, true)
		}

		// Unit Body
		var c color.Color
		if u.Faction == FactionPlayer {
			if u.Type == TypeTank {
				c = colTankP
			} else {
				c = colSoldierP
			}
		} else {
			if u.Type == TypeTank {
				c = colTankE
			} else {
				c = colSoldierE
			}
		}

		if u.Type == TypeTank {
			vector.DrawFilledRect(screen, float32(u.X-u.Radius), float32(u.Y-u.Radius), float32(u.Radius*2), float32(u.Radius*2), c, true)
			// Turret
			vector.StrokeLine(screen, float32(u.X), float32(u.Y), float32(u.X+u.Radius), float32(u.Y), 2, c, true)
		} else {
			vector.DrawFilledCircle(screen, float32(u.X), float32(u.Y), float32(u.Radius), c, true)
		}

		// Health Bar
		barWidth := float32(u.Radius * 2)
		hpPct := float32(u.Health / u.MaxHealth)
		vector.DrawFilledRect(screen, float32(u.X-u.Radius), float32(u.Y-u.Radius-6), barWidth, 4, color.RGBA{100, 0, 0, 255}, true)
		vector.DrawFilledRect(screen, float32(u.X-u.Radius), float32(u.Y-u.Radius-6), barWidth*hpPct, 4, color.RGBA{0, 255, 0, 255}, true)
	}

	// Draw Projectiles
	for _, p := range g.projectiles {
		vector.DrawFilledCircle(screen, float32(p.X), float32(p.Y), 3, colProjectile, true)
	}

	// Draw Selection Box
	if g.isSelecting {
		x := float32(g.selectionStart.X)
		y := float32(g.selectionStart.Y)
		w := float32(g.selectionEnd.X - g.selectionStart.X)
		h := float32(g.selectionEnd.Y - g.selectionStart.Y)
		vector.DrawFilledRect(screen, x, y, w, h, color.RGBA{255, 255, 255, 50}, true)
		vector.StrokeRect(screen, x, y, w, h, 1, colSelectBox, true)
	}

	// Draw UI
	vector.DrawFilledRect(screen, float32(screenWidth-uiWidth), 0, float32(uiWidth), float32(screenHeight), colUIBg, true)
	ebitenutil.DebugPrintAt(screen, fmt.Sprintf("Money: $%d", g.money), screenWidth-uiWidth+10, 20)

	// Buttons
	drawButton(screen, screenWidth-uiWidth+10, 50, "Tank ($500)")
	drawButton(screen, screenWidth-uiWidth+10, 100, "Soldier ($100)")

	ebitenutil.DebugPrintAt(screen, fmt.Sprintf("Wave: %d", g.waveCount), 10, 10)
}

func drawButton(screen *ebiten.Image, x, y int, text string) {
	vector.DrawFilledRect(screen, float32(x), float32(y), 130, 40, color.RGBA{100, 100, 100, 255}, true)
	ebitenutil.DebugPrintAt(screen, text, x+10, y+12)
}

func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	return screenWidth, screenHeight
}

func main() {
	rand.Seed(time.Now().UnixNano())
	ebiten.SetWindowSize(screenWidth, screenHeight)
	ebiten.SetWindowTitle("Go Red Alert Clone (Playable)")

	game := NewGame()

	if err := ebiten.RunGame(game); err != nil {
		log.Fatal(err)
	}
}
