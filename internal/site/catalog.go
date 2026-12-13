package site

import (
	"context"
	"fmt"
	"sort"
)

type catalog struct {
	courses []Course
	bySlot  map[int][]Object
}

// Switch deployments drain active sessions before restarting. Earlier servers
// report all Deluxe ghosts under data type zero, but still return the correct
// ranking category in the persistence slot. Prefer replay-derived boards as
// soon as the server supplies them.
func (g *Game) catalog(ctx context.Context) (catalog, error) {
	rows, err := get[items[Course]](ctx, g.api, "/courses")
	c := catalog{courses: rows}
	if err != nil || g.Slug != "mk8d" {
		return c, err
	}
	count := 0
	for _, row := range rows {
		if row.Ghosts > 0 && row.Course != 0 {
			return c, nil
		}
		count += row.Ghosts
	}
	if count == 0 {
		return c, nil
	}
	groups := map[int][]Object{}
	seen := map[uint64]bool{}
	for start := 0; start < count; {
		page, err := getList[Object](ctx, g.api, "/courses/0/ghosts?"+q(100, start, ""))
		if err != nil {
			return c, err
		}
		// A changing collection may span two cache generations. Do not mix them.
		if page.Total != count || len(page.Items) == 0 {
			return c, nil
		}
		for _, o := range page.Items {
			if seen[o.ID] || o.DataType != 0 || o.TimeMS != 0 || o.Course == nil || *o.Course != 0 {
				return c, nil
			}
			seen[o.ID] = true
			n := 65535
			if o.Slot != nil && *o.Slot >= 0 && *o.Slot < 192 {
				n = *o.Slot
			}
			o.Course = &n
			groups[n] = append(groups[n], o)
		}
		start += len(page.Items)
	}
	if len(seen) != count || len(groups[0]) == count {
		return c, nil
	}
	c.bySlot = groups
	c.courses = nil
	added := map[int]bool{}
	for _, row := range rows {
		row.Ghosts = len(groups[row.Course])
		if row.Ghosts != 0 || row.Ranked != 0 {
			c.courses = append(c.courses, row)
		}
		added[row.Course] = true
	}
	for n, group := range groups {
		if !added[n] {
			c.courses = append(c.courses, Course{Course: n, Ghosts: len(group)})
		}
	}
	sort.Slice(c.courses, func(i, j int) bool { return c.courses[i].Course < c.courses[j].Course })
	return c, nil
}

func (c catalog) ghosts(ctx context.Context, g *Game, n, limit, offset int) (Page[Object], error) {
	if c.bySlot == nil {
		return getList[Object](ctx, g.api, fmt.Sprintf("/courses/%d/ghosts?%s", n, q(limit, offset, "")))
	}
	group := c.bySlot[n]
	return Page[Object]{Total: len(group), Offset: offset, Limit: limit, Items: group[min(offset, len(group)):min(offset+limit, len(group))]}, nil
}
