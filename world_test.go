package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestCombat(t *testing.T) {
	a, d := newEntity(hero, 0, 0), newEntity(kinds['o'], 0, 0)
	if got := hitChance(a, d); got != 70 { // 70 + 5 * (2 accuracy - 2 armour)
		t.Fatalf("hero vs orc should hit 70%% of the time, got %d", got)
	}
	a.Atk, a.Def, d.Def = 100, 100, 0
	if hitChance(a, d) != 95 || hitChance(d, a) != 20 {
		t.Fatal("hit chance should stay between 20% and 95%")
	}

	// Hitting until the rat dies: every hit deals 1 to the hero's damage (sword included), and the kill
	// is counted.
	w := NewWorld([]string{
		"####",
		"#@r#",
		"####",
	})
	rat := w.Monsters[0]
	rat.MaxHP, rat.HP = 1000, 1000
	for range 200 {
		before := rat.HP
		w.Player.HP = w.Player.MaxHP // keep it alive for the test
		w.Step(1, 0)
		if lost := before - rat.HP; lost < 0 || lost > w.Player.Dmg {
			t.Fatalf("a hit should deal 1 to %d, dealt %d", w.Player.Dmg, lost)
		}
	}
	rat.HP = 1
	for i := 0; len(w.Monsters) > 0; i++ {
		if i > 100 {
			t.Fatal("the hero never lands a hit")
		}
		w.Player.HP = w.Player.MaxHP // keep it alive for the test
		w.Step(1, 0)
	}
	if w.Kills != 1 || !slices.Contains(w.Log, "The rat dies.") {
		t.Fatalf("the kill should be counted and logged, got %d kills, log %q", w.Kills, w.Log)
	}
}

func TestRegenAndDeath(t *testing.T) {
	w := NewWorld([]string{
		"####",
		"#@.#",
		"####",
	})
	w.Player.HP = 10
	for range 100 {
		w.Step(0, 0)
	}
	if w.Player.HP != 10 {
		t.Fatalf("the hero should never regain HP by waiting, got %d", w.Player.HP)
	}
	w.damage(w.Player, 100)
	if !w.Over || w.Score() != 100 {
		t.Fatalf("death should end the run with depth 1 scoring 100, got over=%v score=%d", w.Over, w.Score())
	}
}

func TestStairs(t *testing.T) {
	w := NewWorld([]string{
		"####",
		"#@>#",
		"####",
	})
	body := w.Player
	w.Step(1, 0)
	if w.Depth != 2 || w.Player != body || w.Level[body.Y][body.X] != '.' {
		t.Fatalf("stairs should take the hero to the start of floor 2, got depth %d at %d,%d", w.Depth, body.X, body.Y)
	}
}

func TestBosses(t *testing.T) {
	w := NewGame(7, classes[0])
	if len(w.bosses) != len(bossKinds) {
		t.Fatalf("a run should meet all %d bosses in turn, got %q", len(bossKinds), w.bosses)
	}
	w.Depth = bossEvery - 1
	w.descend()
	var boss *Entity
	for _, m := range w.Monsters {
		if m.Boss {
			boss = m
		}
	}
	if boss == nil || boss.Name != kinds[w.bosses[0]].Name || strings.Contains(strings.Join(w.Level, ""), ">") {
		t.Fatalf("floor %d should hold the run's first boss and no open stairs", bossEvery)
	}

	// Killing a boss opens the stairs where it stood.
	w = NewWorld([]string{
		"#####",
		"#@D.#",
		"#####",
	})
	w.damage(w.Monsters[0], 1000)
	if len(w.Monsters) != 0 || w.Level[1][2] != '>' {
		t.Fatalf("killing the boss should open the stairs, got %q", w.Level[1])
	}
}

// Every generated floor must be walled in, have one start and one stairs, and be fully connected.
func TestGenerate(t *testing.T) {
	for seed := range uint64(200) {
		rng := rand.New(rand.NewPCG(seed, 0))
		for depth := 1; depth <= 2*bossEvery; depth++ {
			var boss byte
			stairs := 1
			if depth%bossEvery == 0 {
				boss, stairs = 'D', 0
			}
			level := generate(rng, depth, boss)
			all := strings.Join(level, "")
			if len(level) != mapH || len(all) != mapW*mapH ||
				strings.Count(all, "@") != 1 || strings.Count(all, ">") != stairs || strings.Count(all, "D") != 1-stairs ||
				level[0] != strings.Repeat("#", mapW) || level[mapH-1] != level[0] {
				t.Fatalf("seed %d depth %d: malformed floor\n%s", seed, depth, strings.Join(level, "\n"))
			}
			for _, c := range all { // every monster belongs on this floor
				if k, ok := kinds[byte(c)]; ok && !k.Boss && !slices.Contains(spawnable(depth), byte(c)) {
					t.Fatalf("seed %d depth %d: %s doesn't belong here", seed, depth, k.Name)
				}
			}
			if boss != 0 && depth > bossEvery { // minions stand within 2 steps of every boss after the first
				b, near := strings.IndexByte(all, boss), 0
				for i, c := range all {
					if _, ok := kinds[byte(c)]; ok && i != b && abs(i%mapW-b%mapW)+abs(i/mapW-b/mapW) <= 2 {
						near++
					}
				}
				if near < minions {
					t.Fatalf("seed %d depth %d: %d monsters near the boss\n%s", seed, depth, near, strings.Join(level, "\n"))
				}
			}
			for _, row := range level {
				if row[0] != '#' || row[mapW-1] != '#' {
					t.Fatalf("seed %d depth %d: open side wall\n%s", seed, depth, strings.Join(level, "\n"))
				}
			}

			// Flood fill from the start must reach every open tile, going round barrels, crates and
			// bookcases: they stand where they cut nothing off.
			start := strings.IndexByte(all, '@')
			seen := map[int]bool{start: true}
			for queue := []int{start}; len(queue) > 0; queue = queue[1:] {
				for _, n := range []int{queue[0] - 1, queue[0] + 1, queue[0] - mapW, queue[0] + mapW} {
					if all[n] != '#' && !strings.ContainsRune("678_", rune(all[n])) && !seen[n] {
						seen[n] = true
						queue = append(queue, n)
					}
				}
			}
			scenery := strings.Count(all, "6") + strings.Count(all, "7") + strings.Count(all, "8") + strings.Count(all, "_")
			// Nor may they cut a dry way, the only kind monsters and the bots take.
			sx, sy := start%mapW, start/mapW
			dry := walkable(func(x, y int) byte { return level[y][x] }, sx, sy)
			blocked := walkable(func(x, y int) byte {
				if c := level[y][x]; c != '6' && c != '7' && c != '8' {
					return c
				}
				return '#'
			}, sx, sy)
			for p := range dry {
				if c := level[p[1]][p[0]]; c != '6' && c != '7' && c != '8' && !blocked[p] {
					t.Fatalf("seed %d depth %d: scenery cuts off %v from the start by dry ways\n%s", seed, depth, p, strings.Join(level, "\n"))
				}
			}
			if open := len(all) - strings.Count(all, "#") - scenery; len(seen) != open {
				t.Fatalf("seed %d depth %d: reached %d of %d open tiles\n%s", seed, depth, len(seen), open, strings.Join(level, "\n"))
			}
		}
	}
}

func TestSightAndPaths(t *testing.T) {
	// An orc behind a wall doesn't notice the player, though it is well within range.
	w := NewWorld([]string{
		"#######",
		"#@.#.o#",
		"#######",
	})
	w.Step(0, 0)
	if orc := w.Monsters[0]; orc.X != 5 || orc.hunting {
		t.Fatalf("orc without line of sight should stay put, got %+v", orc)
	}

	// Once hunting, a monster walks around a wall even when that means first moving away.
	w = NewWorld([]string{
		"#######",
		"#@....#",
		"#####.#",
		"#o....#",
		"#######",
	})
	orc := w.Monsters[0]
	orc.hunting, orc.goalX, orc.goalY = true, 1, 1
	w.Step(0, 0)
	if orc.X != 2 || orc.Y != 3 {
		t.Fatalf("orc should head right, around the wall, got %d,%d", orc.X, orc.Y)
	}
}

func TestUnreachableHeroGetsNoMana(t *testing.T) {
	// The hero amid a pool, where monsters never go: the orc hunts it but can't get there, so it's no
	// threat and brings no mana back.
	w := NewWorld([]string{
		"#########",
		"#.......#",
		"#.~~~~~.#",
		"#.~~@~~.#",
		"#.~~~~~.#",
		"#o......#",
		"#########",
	})
	orc := w.Monsters[0]
	orc.Sleep = 0
	w.Mana, w.MaxMana = 0, 10
	spotted := 0
	for range 100 {
		w.Step(0, 0)
		if orc.Spotted {
			spotted++
		}
	}
	if !orc.hunting || spotted > 1 || w.Mana != 0 {
		t.Fatalf("an orc that can't reach the hero should hunt on without bringing mana, got hunting %v, spotted %d times, mana %d",
			orc.hunting, spotted, w.Mana)
	}
	w.Player.HP, w.Player.MaxHP = 1000, 1000
	w.Step(0, -1) // out of the pool, where the orc can come
	w.Step(0, -1)
	orc.MaxHP, orc.HP = 1000, 1000
	for range manaEvery {
		w.Step(0, 0)
	}
	if w.Mana == 0 {
		t.Fatal("mana should come back once the orc can reach the hero")
	}
}

func TestFOV(t *testing.T) {
	w := NewWorld([]string{
		"#########",
		"#@..#...#",
		"#########",
	})
	if !w.Visible[1][3] || !w.Visible[1][4] || w.Visible[1][5] {
		t.Fatalf("should see up to and including the wall, not past it, got %v", w.Visible[1])
	}
	w.Player.X = 7 // as if it walked around
	w.updateFOV()
	if w.Visible[1][2] || !w.Seen[1][2] {
		t.Fatal("tiles out of sight should stay remembered")
	}
}

func TestMonstersByDepth(t *testing.T) {
	names := func(depth int) (ns []string) {
		for _, c := range spawnable(depth) {
			ns = append(ns, kinds[c].Name)
		}
		return ns
	}
	if got := names(1); !slices.Contains(got, "rat") || slices.Contains(got, "orc") {
		t.Fatalf("floor 1 should have rats but no orcs, got %v", got)
	}
	if got := names(9); slices.Contains(got, "rat") || !slices.Contains(got, "orc") {
		t.Fatalf("floor 9 should have orcs but no rats, got %v", got)
	}
	if deep := names(100); len(deep) < 5 || !slices.Contains(deep, "demon") {
		t.Fatalf("the deep should keep a mix of the deepest monsters, got %v", deep)
	}

	rat := kinds['r'].at(9) // two steps of 4 floors below floor 1
	if rat.MaxHP != 6 || rat.Atk != 2 || rat.Dmg != 4 || rat.XP != 4 {
		t.Fatalf("a rat on floor 9 should be stronger, got %+v", rat)
	}
}

func TestLevels(t *testing.T) {
	w := NewWorld([]string{
		"###",
		"#@#",
		"###",
	})
	was := w.Player.Kind
	w.Player.HP = 1
	w.gainXP(xpFor(1) + xpFor(2)) // straight to level 3
	p := w.Player
	if p.HP != p.MaxHP {
		t.Fatalf("a level should restore all HP, got %d/%d", p.HP, p.MaxHP)
	}
	if w.ExpLevel != 3 || w.XP != 0 || p.MaxHP != was.MaxHP+10 || p.Atk != was.Atk+2 || p.Dmg != was.Dmg+1 || p.Def != was.Def+1 {
		t.Fatalf("level 3 should add 10 HP, 2 accuracy, 1 damage and 1 armour, got level %d %+v", w.ExpLevel, p.Kind)
	}
}

// A turn records what the screen needs to animate it: HP changes, where creatures started, and who
// lunged where.
func TestTurnRecords(t *testing.T) {
	w := NewWorld([]string{
		"######",
		"#@r..#",
		"######",
	})
	rat := w.Monsters[0]
	w.Step(1, 0)
	if w.Player.Lunge != [2]int{1, 0} {
		t.Fatalf("the hero striking east should lunge east, got %v", w.Player.Lunge)
	}
	hits := w.TakeHits()
	if len(hits) == 0 || hits[0].To != rat || hits[0].Kind != 'd' && hits[0].Kind != 'm' {
		t.Fatalf("the hero's blow on the rat should be recorded first, got %+v", hits)
	}
	if len(w.TakeHits()) != 0 {
		t.Fatal("taking the hits should clear them")
	}

	w = runAs(classNamed("archer"), "#######", "#@...o#", "#######")
	w.Step(1, 0)
	if w.Player.Lunge != [2]int{} || len(w.Shots) != 1 {
		t.Fatal("shooting from range should not lunge")
	}

	w = NewWorld([]string{"####", "#@.#", "####"})
	w.Player.HP = w.Player.MaxHP - 3
	w.heal(w.Player, 20)
	if hs := w.TakeHits(); len(hs) != 1 || hs[0].Kind != 'h' || hs[0].Amount != 3 {
		t.Fatalf("healing should record only what it restored, got %+v", hs)
	}
	w.Player.Poison = 1
	w.Step(1, 0)
	if w.Player.FromX != 1 || w.Player.X != 2 {
		t.Fatal("the hero should remember where it began the turn")
	}
	if hs := w.TakeHits(); len(hs) != 1 || hs[0].Kind != 'p' {
		t.Fatalf("poison should be recorded as poison, got %+v", hs)
	}
}

func TestDescribeAndHistory(t *testing.T) {
	w := NewWorld([]string{
		"#######",
		"#@.o.>#",
		"#######",
	})
	orc := w.Monsters[0]
	orc.Sleep = -1
	w.Floor = append(w.Floor, &Item{ItemKind: goldKey, X: 2, Y: 1})
	for x, want := range map[int]string{
		1: "you, the floor",
		2: "gold key, the floor",
		3: fmt.Sprintf("orc (%d/%d HP, asleep) hits you %d%% for 1-%d, you hit it 100%%, the floor", orc.HP, orc.MaxHP, hitChance(orc, w.Player), orc.Dmg),
		5: "stairs down",
	} {
		if got := w.Describe(x, 1); got != want {
			t.Fatalf("looking at %d,1 should say %q, got %q", x, want, got)
		}
	}
	w.Seen[1][5] = false
	if got := w.Describe(5, 1); got != "You haven't seen that." {
		t.Fatalf("an unseen tile should stay unknown, got %q", got)
	}

	for i := range maxHistory + 5 {
		w.say("message %d", i)
	}
	if len(w.History) != maxHistory || w.History[maxHistory-1] != fmt.Sprintf("message %d", maxHistory+4) {
		t.Fatalf("the history should keep the last %d messages, got %d", maxHistory, len(w.History))
	}
}

func TestTurnSounds(t *testing.T) {
	w := NewWorld([]string{
		"#####",
		"#@o>#",
		"#####",
	})
	orc := w.Monsters[0]
	orc.Sleep, orc.HP = -1, 1 // a sleeper is always hit
	g := &Game{world: w}
	g.playTurn(nil)
	w.Step(1, 0)
	if got := g.playTurn(w.TakeHits()); !got["kill"] || got["hurt"] || got["stairs"] {
		t.Fatalf("killing the orc should sound a kill and nothing else, got %v", got)
	}
	w.Step(1, 0)
	w.Step(1, 0)
	got := g.playTurn(w.TakeHits())
	if !got["stairs"] {
		t.Fatalf("going down the stairs should sound, got %v", got)
	}

	loadSounds()
	for name := range got {
		if len(sounds[name]) == 0 {
			t.Errorf("the %s sound has no file", name)
		}
	}
	for _, name := range append(areaTracks, "title", "boss", "ending") {
		if _, err := audioFiles.Open("audio/" + name + ".ogg"); err != nil {
			t.Errorf("the %s track has no file", name)
		}
	}
	if got := g.track(); got != "area2" {
		t.Fatalf("floor 2 should play area2, got %s", got)
	}
	w.Monsters = append(w.Monsters, &Entity{Kind: Kind{Boss: true}})
	if got := g.track(); got != "boss" {
		t.Fatalf("a living boss should play the boss track, got %s", got)
	}
	w.Over = true
	if got := g.track(); got != "ending" {
		t.Fatalf("death should play the ending, got %s", got)
	}
}

func TestHeldKeys(t *testing.T) {
	for _, c := range []struct {
		held, sinceTurn int
		playing, want   bool
	}{
		{1, 0, true, true},                       // a press always acts
		{repeatDelay - 1, 99, true, false},       // a short hold doesn't repeat
		{repeatDelay, animTime - 1, true, false}, // while playing, not mid-slide
		{repeatDelay + 5, animTime, true, true},  // but as soon as the slide ends
		{repeatDelay, 0, false, true},            // elsewhere, every animTime
		{repeatDelay + 1, 99, false, false},
		{repeatDelay + animTime, 0, false, true},
	} {
		if got := steps(c.held, c.sinceTurn, c.playing); got != c.want {
			t.Errorf("held %d, %d ticks since the turn, playing %v: steps %v, want %v", c.held, c.sinceTurn, c.playing, got, c.want)
		}
	}
}

func TestPace(t *testing.T) {
	g := &Game{tick: 100, turnTick: 95} // mid-slide
	if dx, dy := g.pace(0, -1, 1); dx != 0 || dy != 0 {
		t.Fatal("a press mid-slide should wait")
	}
	g.tick = 95 + animTime - 1
	if dx, dy := g.pace(0, 0, 0); dx != 0 || dy != 0 {
		t.Fatal("it should wait for the whole slide")
	}
	g.tick++
	if dx, dy := g.pace(0, 0, 0); dx != 0 || dy != -1 {
		t.Fatalf("it should step as the slide ends, got %d,%d", dx, dy)
	}
	if dx, dy := g.pace(0, 0, 0); dx != 0 || dy != 0 {
		t.Fatal("it should step only once")
	}
	if dx, dy := g.pace(1, 0, 1); dx != 1 || dy != 0 {
		t.Fatal("a press after the slide should step at once")
	}

	g.stuck, g.tick = true, g.tick+animTime
	if dx, dy := g.pace(1, 0, repeatDelay+animTime); dx != 0 || dy != 0 {
		t.Fatal("a held key should stop at what it can't get past")
	}
	if dx, dy := g.pace(1, 0, 1); dx != 1 || dy != 0 {
		t.Fatal("pressing again should go ahead")
	}

	g.turnTick, g.mode = g.tick, ""
	g.pace(1, 0, 1)
	g.mode = "use"
	g.pace(0, 0, 0)
	g.mode, g.tick = "", g.tick+animTime
	if dx, dy := g.pace(0, 0, 0); dx != 0 || dy != 0 {
		t.Fatal("opening a panel should forget a waiting press")
	}
}

func TestPirateAndDruid(t *testing.T) {
	// A pirate beside the hero hits until it steals, then is gone with a quarter of the gold.
	w := NewWorld([]string{
		"#####",
		"#@t.#",
		"#####",
	})
	pirate := w.Monsters[0]
	pirate.Sleep, pirate.Atk = 0, 100
	w.Gold, w.Found = 100, 100
	for i := 0; len(w.Monsters) > 0; i++ {
		if i > 100 {
			t.Fatal("the pirate never steals")
		}
		w.Player.HP = w.Player.MaxHP // keep it alive for the test
		w.Step(0, 0)
	}
	if w.Gold != 75 || w.Kills != 0 || !slices.Contains(w.Log, "The pirate grabs 25 gold and vanishes!") {
		t.Fatalf("the pirate should take 25 of 100 gold and vanish, got %d gold, %d kills, log %q", w.Gold, w.Kills, w.Log)
	}

	// A druid heals a wounded monster it can see rather than fight.
	w = NewWorld([]string{
		"#######",
		"#@.d.o#",
		"#######",
	})
	druid, orc := w.Monsters[0], w.Monsters[1]
	druid.Sleep, orc.HP = 0, 1
	w.Step(0, 0)
	if orc.HP != 1+druid.Heals || !slices.Contains(w.Log, "The druid heals the orc.") {
		t.Fatalf("the druid should heal the orc by %d, got HP %d, log %q", druid.Heals, orc.HP, w.Log)
	}
}

func TestScenery(t *testing.T) {
	w := NewWorld([]string{
		"#####",
		"#6@8#",
		"#####",
	})
	w.Step(-1, 0)
	if w.Level[1][1] != '.' || !strings.HasPrefix(w.Log[0], "You smash the barrel.") {
		t.Fatalf("walking into a barrel should smash it, got %q, log %q", w.Level[1], w.Log)
	}
	w.Step(1, 0)
	if w.Level[1][3] != '9' {
		t.Fatalf("walking into a bookcase should search it, got %q", w.Level[1])
	}
	floor := len(w.Floor)
	w.Step(1, 0)
	if len(w.Floor) != floor || w.Player.X != 2 {
		t.Fatal("a searched bookcase should hold nothing more, and still block the way")
	}

	// Floors hold some, and a bookcase that holds anything holds a scroll.
	found := 0
	for seed := range uint64(20) {
		found += strings.Count(strings.Join(generate(rand.New(rand.NewPCG(seed, 0)), 3, 0), ""), "8")
	}
	if found == 0 {
		t.Fatal("20 floors should hold a bookcase between them")
	}
	for seed := range uint64(50) {
		w := NewWorld([]string{"####", "#@8#", "####"})
		w.rng = rand.New(rand.NewPCG(seed, 0))
		w.Step(1, 0)
		if its := w.ItemsAt(1, 1); len(its) > 0 && its[0].Class != 's' {
			t.Fatalf("a bookcase should only hold scrolls, got a %s", its[0].Name)
		}
	}
}

func TestShrine(t *testing.T) {
	seen := map[string]bool{}
	for seed := range uint64(30) {
		w := NewWorld([]string{"#####", "#._.#", "#.@.#", "#...#", "#####"})
		w.rng = rand.New(rand.NewPCG(seed, 0))
		w.Player.HP = 1
		w.Step(0, -1)
		if w.Level[1][2] != '3' || w.Player.Y != 2 {
			t.Fatalf("praying should leave a cold shrine in the way, got %q", w.Level[1])
		}
		switch {
		case w.ExpLevel == 2:
			seen["level"] = true
		case len(w.Monsters) == 1:
			seen["monster"] = true
		case w.Player.HP == w.Player.MaxHP:
			seen["healed"] = true
		default:
			t.Fatalf("seed %d: praying did nothing: %q", seed, w.Log)
		}
		w.Step(0, -1)
		if w.ExpLevel > 2 || len(w.Monsters) > 1 {
			t.Fatal("a cold shrine should answer no more prayers")
		}
	}
	if len(seen) != 3 {
		t.Fatalf("30 prayers should heal, give a level and bring a monster, got %v", seen)
	}
	found := 0
	for seed := range uint64(20) {
		found += strings.Count(strings.Join(generate(rand.New(rand.NewPCG(seed, 0)), 3, 0), ""), "_")
	}
	if found == 0 {
		t.Fatal("20 floors should hold a shrine between them")
	}
}
