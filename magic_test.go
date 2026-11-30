package main

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// runAs starts a run as a class on a hand-drawn level.
func runAs(c *Class, level ...string) *World {
	w := newRun(rand.New(rand.NewPCG(1, 0)), c)
	w.load(level)
	return w
}

func classNamed(name string) *Class {
	return classes[slices.IndexFunc(classes, func(c *Class) bool { return c.Name == name })]
}

func TestClasses(t *testing.T) {
	for _, c := range classes {
		w := runAs(c, "###", "#@#", "###")
		if len(w.Inventory) != len(c.Start) || len(w.Spells) != len(c.Spells) || w.Mana != c.Mana {
			t.Fatalf("%s should start with %v, spells %v and %d mana", c.Name, c.Start, c.Spells, c.Mana)
		}
		for _, it := range w.Inventory {
			if !it.Worn {
				t.Fatalf("%s should start with its %s in use", c.Name, it.Name)
			}
		}
		for _, s := range w.Spells {
			if w.cost(s) > w.Mana {
				t.Fatalf("%s should start with the mana to cast %s", c.Name, s.Name)
			}
		}
	}
}

func TestBow(t *testing.T) {
	w := runAs(classNamed("archer"), "#######", "#@...o#", "#######")
	orc := w.Monsters[0]
	orc.MaxHP, orc.HP = 1000, 1000
	if w.Player.Range != 5 {
		t.Fatalf("an archer with a bow should reach 5 tiles, got %d", w.Player.Range)
	}
	for range 20 {
		w.Player.HP = w.Player.MaxHP
		w.Step(1, 0)
	}
	if orc.HP == 1000 || w.Player.X != 1 {
		t.Fatal("moving toward a monster in line should shoot it, not walk")
	}
}

func TestSpells(t *testing.T) {
	w := runAs(classNamed("mage"), "#######", "#@...o#", "#######")
	orc := w.Monsters[0]
	w.Cast(0, 1, 0)
	if orc.HP >= orc.MaxHP || w.Mana != 15-3 || len(w.Shots) != 1 {
		t.Fatalf("fire bolt should hit the orc for 3 mana, got orc %d/%d, mana %d", orc.HP, orc.MaxHP, w.Mana)
	}

	w = runAs(classNamed("cleric"), "###", "#@#", "###")
	w.Player.HP, w.Player.Poison = 3, 5
	w.Cast(0, 0, 0)
	if w.Player.HP <= 3 || w.Player.Poison != 0 {
		t.Fatalf("heal should restore HP and cure poison, got HP %d poison %d", w.Player.HP, w.Player.Poison)
	}
	if w.Mana != 0 {
		t.Fatalf("heal should take all the mana, left %d", w.Mana)
	}
	w.Mana, w.Player.HP = w.MaxMana-1, 3
	w.Cast(0, 0, 0)
	if w.Player.HP != 3 {
		t.Fatal("heal should need full mana")
	}

	w = runAs(classNamed("mage"), "###", "#@#", "###")
	w.Mana = 1
	w.Cast(0, 1, 0)
	if w.Mana != 1 || w.Log[0] != "You don't have the mana for that." {
		t.Fatal("casting without the mana should do nothing")
	}
}

func TestSleep(t *testing.T) {
	w := NewWorld([]string{
		"######",
		"#@.o.#",
		"######",
	})
	orc := w.Monsters[0]
	w.lull(8)
	w.Step(0, 0)
	w.Step(0, 0)
	if orc.X != 3 || orc.Sleep == 0 {
		t.Fatal("a sleeping orc should stay put")
	}
	if hitChance(w.Player, orc) != 100 {
		t.Fatal("a sleeper should always be hit")
	}
	w.damage(orc, 1)
	if orc.Sleep != 0 {
		t.Fatal("being hit should wake it")
	}

	// A monster asleep on its own wakes only by chance, and only once it could see the hero.
	w = NewWorld([]string{
		"#########",
		"#@..#..o#",
		"#########",
	})
	w.Monsters[0].Sleep = -1
	for range 50 {
		w.Step(0, 0)
	}
	if w.Monsters[0].Sleep != -1 {
		t.Fatal("a sleeper that can't see the hero should never wake")
	}

	// A third of a floor starts asleep, and two thirds for the quiet thief.
	for _, c := range []struct {
		class    string
		min, max int
	}{{"warrior", 5, 15}, {"thief", 15, 25}} {
		w := runAs(classNamed(c.class), "################################", "#@oooooooooooooooooooooooooooooo#", "################################")
		w.settle()
		n := 0
		for _, m := range w.Monsters {
			if m.Sleep != 0 {
				n++
			}
		}
		if n < c.min || n > c.max {
			t.Fatalf("%s should find %d-%d of 30 monsters asleep, got %d", c.class, c.min, c.max, n)
		}
	}
}

func TestStatuses(t *testing.T) {
	w := NewWorld([]string{
		"###",
		"#@#",
		"###",
	})
	w.Player.Poison = 3
	hp := w.Player.HP
	for range 5 {
		w.Step(0, 0)
	}
	if w.Player.Poison != 0 || w.Player.HP != hp-3 {
		t.Fatalf("3 turns of poison should cost 3 HP, got %d", hp-w.Player.HP)
	}
}

func TestTomesAndMana(t *testing.T) {
	w := NewWorld([]string{
		"#######",
		"#@.#..#",
		"#..#.z#",
		"#.....#",
		"#######",
	})
	w.Inventory = append(w.Inventory, &Item{ItemKind: kindNamed("tome of heal")})
	w.Use(1)
	if len(w.Spells) != 1 || w.Spells[0].Name != "heal" || w.MaxMana == 0 {
		t.Fatal("a warrior reading a tome should learn its spell and gain some mana")
	}
	w.Mana = 0
	for range manaEvery * 2 {
		w.Step(0, 0)
	}
	if w.Mana != 0 {
		t.Fatalf("mana should not come back while nothing hunts the hero, got %d", w.Mana)
	}
	z := w.Monsters[0] // held in a net, so it hunts without ever arriving
	z.Sleep, z.Held, z.hunting, z.goalX, z.goalY = 0, 100, true, w.Player.X, w.Player.Y
	for range manaEvery * 2 {
		w.Step(0, 0)
	}
	if w.Mana != 2 {
		t.Fatalf("mana should come back 1 every %d turns while hunted, got %d", manaEvery, w.Mana)
	}
	max := w.MaxMana
	w.gainXP(xpFor(1))
	if w.MaxMana != max+2 {
		t.Fatal("levelling should raise a caster's mana")
	}
}

func TestLightningBlinkNet(t *testing.T) {
	w := runAs(classNamed("mage"), "#########", "#@.o.o.##", "#########")
	w.Spells, w.Mana = []*Spell{spellNamed("lightning"), spellNamed("blink"), spellNamed("net")}, 50
	a, b := w.Monsters[0], w.Monsters[1]
	a.MaxHP, a.HP, b.MaxHP, b.HP = 100, 100, 100, 100
	w.Cast(0, 1, 0)
	if a.HP == 100 || b.HP == 100 || len(w.Shots) != 2 {
		t.Fatalf("lightning should strike both orcs in the line, got HP %d and %d", a.HP, b.HP)
	}

	// Blink jumps over the sleeping orcs to the farthest free tile, 4 away at most.
	w = runAs(classNamed("mage"), "#########", "#@o.o...#", "#########")
	w.Spells, w.Mana = []*Spell{spellNamed("blink")}, 50
	for _, m := range w.Monsters {
		m.Sleep = 100
	}
	w.Cast(0, 1, 0)
	if w.Player.X != 5 {
		t.Fatalf("blink should land 4 tiles on, past the orcs, got x %d", w.Player.X)
	}

	w = runAs(classNamed("mage"), "#######", "#@...o#", "#######")
	w.Spells, w.Mana = []*Spell{spellNamed("net")}, 50
	orc := w.Monsters[0]
	orc.Sleep, orc.hunting, orc.goalX, orc.goalY = 0, true, 1, 1
	w.Cast(0, 1, 0)
	for range 3 {
		w.Step(0, 0)
	}
	if orc.X != 5 || orc.Held == 0 || !strings.Contains(w.Describe(5, 1), "netted") {
		t.Fatalf("a netted orc should stay put, got x %d, held %d", orc.X, orc.Held)
	}
}

func TestSneakAttack(t *testing.T) {
	// With 1 damage every hit rolls 1, so only the sneak attack can make it more: half again, rounded up.
	lost := func(c *Class, sleep int) int {
		w := runAs(c, "####", "#@o#", "####")
		orc := w.Monsters[0]
		orc.Sleep, orc.MaxHP, orc.HP, orc.Def = sleep, 100, 100, -100
		w.Player.Dmg = 1
		w.Step(1, 0)
		return 100 - orc.HP
	}
	thief, warrior := classNamed("thief"), classNamed("warrior")
	if lost(thief, 100) != 2 || lost(warrior, 100) != 1 || lost(thief, 0) != 1 {
		t.Fatalf("only the thief should deal a sleeper more, got %d, warrior %d, awake %d", lost(thief, 100), lost(warrior, 100), lost(thief, 0))
	}
}
