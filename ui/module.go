package ui

import "webtyp.com/svg"

// ID es la identidad de la pantalla del módulo: prefijo RBAC en el servidor y ruta de navegación en el cliente.
const ID = "supply_manager"

// Label es el texto del ítem de navegación.
const Label = "Insumos"

const (
	IconSupply    = svg.Icon("supply")
	IconItems     = svg.Icon("supply_items")
	IconLocations = svg.Icon("supply_locations")
)
