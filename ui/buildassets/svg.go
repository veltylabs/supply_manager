// Package buildassets entrega al build los íconos del módulo: solo la referencia llega al navegador.
package buildassets

import (
	"github.com/veltylabs/supply_manager/ui"
	"webtyp.com/svg/sprite"
)

// boxPath es el único dibujo que comparten los tres íconos: una caja.
const boxPath = "M2 4l6-3 6 3v8l-6 3-6-3V4zm6-1.7L4.2 4.2 8 6.1l3.8-1.9L8 2.3zM3 5.4v6l4.5 2.2V7.6L3 5.4zm10 0L8.5 7.6v6L13 11.4v-6z"

// IconSvg entrega al build los íconos de suministros, ítems y ubicaciones.
func IconSvg() *sprite.Sprite {
	return sprite.NewSprite(
		sprite.Define(ui.IconSupply, "0 0 16 16", sprite.Path(boxPath)),
		sprite.Define(ui.IconItems, "0 0 16 16", sprite.Path(boxPath)),
		sprite.Define(ui.IconLocations, "0 0 16 16", sprite.Path(boxPath)),
	)
}
