package supplymanager

import (
	"webtyp.com/input"
	"webtyp.com/model"
)

// Definition es la declaración completa del módulo supply_manager: sus tablas, modelos de lectura,
// capacidades permitidas y reglas de negocio.
var Definition = model.ModuleDefinition{
	Name: "supply_manager",
	Entities: []model.Definition{
		SupplyItemModel,
		SupplyLocationModel,
		SupplyBatchModel,
		SupplyStockLevelModel,
		SupplyMovementModel,
		SupplyOperationModel,
		ExpiringStockModel,
		LowStockModel,
	},
	Industries: model.AnyIndustry(),
	Uses:       []model.ModuleUse{model.ManagesEverything, model.WorksWithAllRecords, model.SeesOwnRecords},
}

// Unidades en las que se cuenta un artículo. El select del formulario toma sus opciones de estas.
const (
	UnitPiece = "PIECE"
	UnitBox   = "BOX"
	UnitPair  = "PAIR"
	UnitMl    = "ML"
	UnitGram  = "GRAM"
)

// NoBatchNumber es el número de lote de un insumo que no tiene lote: se pasa explícitamente en una recepción.
const NoBatchNumber = "NO-BATCH"

// Clases de operación de stock permitidas en SupplyOperation.Kind.
const (
	OperationReceive  = "receive"
	OperationEntry    = "entry"
	OperationOutput   = "output"
	OperationTransfer = "transfer"
)

// SupplyItemModel es un insumo clínico (guantes, jeringas, gasas). No se vende y no tiene precio aquí.
var SupplyItemModel = model.Definition{
	Name:  "supply_item",
	Allow: model.Create | model.Read | model.Update | model.Delete,
	Rules: model.Rules{
		Create: model.AddMyBusinessRule,
		Read:   model.HaveNoBusinessRule,
		Update: model.AddMyBusinessRule,
		Delete: model.AddMyBusinessRule,
	},
	Fields: model.Fields{
		{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}, OmitEmpty: true},
		{Name: "tenant_id", Type: model.Text(), NotNull: true, ServerOnly: true},
		{Name: "sku", Type: input.Text(), Label: "SKU", Item: model.ItemDescription, NotNull: true, Permitted: model.Permitted{Letters: true, Numbers: true, Extra: []rune{'-'}, Minimum: 1, Maximum: 50}},
		{Name: "name", Type: input.Text(), Label: "Name", Item: model.ItemLabel, NotNull: true, Permitted: model.Permitted{Letters: true, Numbers: true, Spaces: true, Tilde: true, Extra: []rune{'.', ',', '(', ')', '-', '/', '%', '+'}, Minimum: 1, Maximum: 255}},
		{Name: "unit", Type: input.Select(), Label: "Unit", NotNull: true},
		{Name: "min_quantity", Type: input.Decimal(), Label: "Minimum quantity", OmitEmpty: true},
		{Name: "is_active", Type: input.Checkbox(), Label: "Active"},
		{Name: "updated_at", Type: model.NanoTime(), OmitEmpty: true, ServerOnly: true},
	},
}

// SupplyLocationModel es un lugar donde se guarda el stock: un almacén, el mostrador o una sala.
var SupplyLocationModel = model.Definition{
	Name:  "supply_location",
	Allow: model.Create | model.Read | model.Update | model.Delete,
	Rules: model.Rules{
		Create: model.AddMyBusinessRule,
		Read:   model.HaveNoBusinessRule,
		Update: model.AddMyBusinessRule,
		Delete: model.AddMyBusinessRule,
	},
	Fields: model.Fields{
		{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}, OmitEmpty: true},
		{Name: "tenant_id", Type: model.Text(), NotNull: true, ServerOnly: true},
		{Name: "name", Type: input.Text(), Label: "Name", Item: model.ItemLabel, NotNull: true, Permitted: model.Permitted{Letters: true, Numbers: true, Spaces: true, Tilde: true, Minimum: 1, Maximum: 100}},
		// room_id es la sala (box) que esta ubicación abastece, una referencia suave a room_layout; "" = ninguna. A lo sumo una
		// ubicación activa por sala.
		{Name: "room_id", Type: model.Text(), OmitEmpty: true},
		{Name: "is_active", Type: input.Checkbox(), Label: "Active"},
		{Name: "updated_at", Type: model.NanoTime(), OmitEmpty: true, ServerOnly: true},
	},
}

// SupplyBatchModel es un lote de un artículo (un insumo sin lote usa NoBatchNumber).
// expiration_date es segundos Unix UTC, 0 = no vence; unit_cost es pesos enteros por unidad, 0 = desconocido.
var SupplyBatchModel = model.Definition{
	Name:  "supply_batch",
	Allow: model.Read,
	Rules: model.Rules{Read: model.HaveNoBusinessRule},
	Fields: model.Fields{
		{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}, OmitEmpty: true},
		{Name: "tenant_id", Type: model.Text(), NotNull: true, ServerOnly: true},
		{Name: "item_id", Type: model.Text(), Ref: &SupplyItemModel, DB: &model.FieldDB{RefColumn: "id"}, NotNull: true},
		{Name: "batch_number", Type: model.Text(), NotNull: true},
		{Name: "expiration_date", Type: model.UnixTime()},
		{Name: "unit_cost", Type: model.Int(), OmitEmpty: true},
		{Name: "is_active", Type: model.Bool()},
		{Name: "updated_at", Type: model.NanoTime(), OmitEmpty: true, ServerOnly: true},
	},
}

// SupplyStockLevelModel es cuánto de un lote hay en una ubicación. Una fila por (ubicación, lote);
// la revisión protege contra actualizaciones concurrentes.
var SupplyStockLevelModel = model.Definition{
	Name:  "supply_stock_level",
	Allow: model.Read,
	Rules: model.Rules{Read: model.HaveNoBusinessRule},
	Fields: model.Fields{
		{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}, OmitEmpty: true},
		{Name: "tenant_id", Type: model.Text(), NotNull: true, ServerOnly: true},
		{Name: "location_id", Type: model.Text(), Ref: &SupplyLocationModel, DB: &model.FieldDB{RefColumn: "id"}, NotNull: true},
		{Name: "batch_id", Type: model.Text(), Ref: &SupplyBatchModel, DB: &model.FieldDB{RefColumn: "id"}, NotNull: true},
		{Name: "quantity", Type: model.Float()},
		{Name: "revision", Type: model.Int()},
		{Name: "updated_at", Type: model.NanoTime(), OmitEmpty: true, ServerOnly: true},
	},
}

// SupplyMovementModel es una entrada de solo adición en el libro mayor de stock. quantity siempre es > 0;
// la dirección viene de movement_type (webtyp.com/stock). No hay actualización ni borrado.
var SupplyMovementModel = model.Definition{
	Name:  "supply_movement",
	Allow: model.Read,
	Rules: model.Rules{Read: model.HaveNoBusinessRule},
	Fields: model.Fields{
		{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}, OmitEmpty: true},
		{Name: "tenant_id", Type: model.Text(), NotNull: true, ServerOnly: true},
		{Name: "batch_id", Type: model.Text(), Ref: &SupplyBatchModel, DB: &model.FieldDB{RefColumn: "id"}, NotNull: true},
		{Name: "location_id", Type: model.Text(), Ref: &SupplyLocationModel, DB: &model.FieldDB{RefColumn: "id"}, NotNull: true},
		{Name: "movement_type", Type: model.Text(), NotNull: true},
		{Name: "quantity", Type: model.Float(), NotNull: true},
		{Name: "source_document_type", Type: model.Text(), Label: "Document type", OmitEmpty: true},
		{Name: "source_document_id", Type: model.Text(), Label: "Document ID", OmitEmpty: true},
		{Name: "note", Type: model.Text(), OmitEmpty: true},
		{Name: "created_at", Type: model.NanoTime(), OmitEmpty: true, ServerOnly: true},
		{Name: "created_by", Type: model.Text(), OmitEmpty: true},
	},
}

// SupplyOperationModel registra cada acción de stock (receive, entry, output, transfer).
// Su regla Create aplica la lógica de stock dentro de la transacción y guarda los ids de movimientos resultantes.
var SupplyOperationModel = model.Definition{
	Name:  "supply_operation",
	Allow: model.Create | model.Read,
	Rules: model.Rules{
		Create: model.AddMyBusinessRule,
		Read:   model.HaveNoBusinessRule,
	},
	Fields: model.Fields{
		{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}, OmitEmpty: true},
		{Name: "tenant_id", Type: model.Text(), NotNull: true, ServerOnly: true},
		{Name: "kind", Type: input.Select(), Label: "Operation", NotNull: true},
		{Name: "item_id", Type: model.Text(), Ref: &SupplyItemModel, DB: &model.FieldDB{RefColumn: "id"}, NotNull: true},
		{Name: "location_id", Type: model.Text(), OmitEmpty: true},
		{Name: "from_location_id", Type: model.Text(), Label: "Origin location", OmitEmpty: true},
		{Name: "to_location_id", Type: model.Text(), Label: "Target location", OmitEmpty: true},
		{Name: "batch_id", Type: model.Text(), OmitEmpty: true},
		{Name: "batch_number", Type: model.Text(), OmitEmpty: true},
		{Name: "expiration_date", Type: model.UnixTime(), OmitEmpty: true},
		{Name: "unit_cost", Type: model.Int(), OmitEmpty: true},
		{Name: "quantity", Type: model.Float(), NotNull: true},
		{Name: "movement_type", Type: model.Text(), OmitEmpty: true},
		{Name: "source_document_type", Type: model.Text(), Label: "Document type", OmitEmpty: true},
		{Name: "source_document_id", Type: model.Text(), Label: "Document ID", OmitEmpty: true},
		{Name: "note", Type: model.Text(), OmitEmpty: true},
		{Name: "actor_id", Type: model.Text(), OmitEmpty: true, ServerOnly: true},
		{Name: "movement_ids", Type: model.Text(), OmitEmpty: true, ServerOnly: true},
		{Name: "created_at", Type: model.NanoTime(), OmitEmpty: true, ServerOnly: true},
	},
}

// Modelos de lectura sin tabla (Allow: model.Read, Rules.Read: AddMyBusinessRule).

// ExpiringStockModel es una fila de stock que vence dentro de within_days días, o ya vencido.
var ExpiringStockModel = model.Definition{
	Name:  "expiring_stock",
	Wire:  true,
	Allow: model.Read,
	Rules: model.Rules{Read: model.AddMyBusinessRule},
	Fields: model.Fields{
		{Name: "within_days", Type: model.Int(), OmitEmpty: true},
		{Name: "item_id", Type: model.Text(), OmitEmpty: true},
		{Name: "item_name", Type: model.Text(), OmitEmpty: true},
		{Name: "batch_id", Type: model.Text(), OmitEmpty: true},
		{Name: "batch_number", Type: model.Text(), OmitEmpty: true},
		{Name: "location_id", Type: model.Text(), OmitEmpty: true},
		{Name: "quantity", Type: model.Float(), OmitEmpty: true},
		{Name: "expiration_date", Type: model.UnixTime(), OmitEmpty: true},
		{Name: "expired", Type: model.Bool(), OmitEmpty: true},
	},
}

// LowStockModel es una fila de artículos activos cuyo total está en o por debajo de su min_quantity.
var LowStockModel = model.Definition{
	Name:  "low_stock",
	Wire:  true,
	Allow: model.Read,
	Rules: model.Rules{Read: model.AddMyBusinessRule},
	Fields: model.Fields{
		{Name: "item_id", Type: model.Text(), OmitEmpty: true},
		{Name: "item_name", Type: model.Text(), OmitEmpty: true},
		{Name: "total", Type: model.Float(), OmitEmpty: true},
		{Name: "min_quantity", Type: model.Float(), OmitEmpty: true},
	},
}

// Argumentos de los lectores y escritores exportados que otros módulos y la aplicación siguen invocando.

var ReceiveStockArgsModel = model.Definition{
	Name: "receive_stock_args",
	Wire: true,
	Fields: model.Fields{
		{Name: "tenant_id", Type: model.Text()},
		{Name: "item_id", Type: model.Text()},
		{Name: "location_id", Type: model.Text()},
		{Name: "batch_number", Type: model.Text()},
		{Name: "expiration_date", Type: model.UnixTime()},
		{Name: "unit_cost", Type: model.Int()},
		{Name: "quantity", Type: model.Float()},
		{Name: "source_document_type", Type: model.Text(), Label: "Document type"},
		{Name: "source_document_id", Type: model.Text(), Label: "Document ID"},
		{Name: "note", Type: model.Text()},
		{Name: "created_by", Type: model.Text()},
	},
}

var RegisterEntryArgsModel = model.Definition{
	Name: "register_entry_args",
	Wire: true,
	Fields: model.Fields{
		{Name: "tenant_id", Type: model.Text()},
		{Name: "item_id", Type: model.Text()},
		{Name: "location_id", Type: model.Text()},
		{Name: "batch_id", Type: model.Text()},
		{Name: "quantity", Type: model.Float()},
		{Name: "note", Type: model.Text()},
		{Name: "created_by", Type: model.Text()},
	},
}

var RegisterOutputArgsModel = model.Definition{
	Name: "register_output_args",
	Wire: true,
	Fields: model.Fields{
		{Name: "tenant_id", Type: model.Text()},
		{Name: "item_id", Type: model.Text()},
		{Name: "location_id", Type: model.Text()},
		{Name: "quantity", Type: model.Float()},
		{Name: "movement_type", Type: model.Text()},
		{Name: "batch_id", Type: model.Text()},
		{Name: "source_document_type", Type: model.Text(), Label: "Document type"},
		{Name: "source_document_id", Type: model.Text(), Label: "Document ID"},
		{Name: "note", Type: model.Text()},
		{Name: "created_by", Type: model.Text()},
	},
}

var TransferStockArgsModel = model.Definition{
	Name: "transfer_stock_args",
	Wire: true,
	Fields: model.Fields{
		{Name: "tenant_id", Type: model.Text()},
		{Name: "item_id", Type: model.Text()},
		{Name: "from_location_id", Type: model.Text(), Label: "Origin location"},
		{Name: "to_location_id", Type: model.Text(), Label: "Target location"},
		{Name: "quantity", Type: model.Float()},
		{Name: "note", Type: model.Text()},
		{Name: "created_by", Type: model.Text()},
	},
}

var ListStockArgsModel = model.Definition{
	Name: "list_stock_args",
	Wire: true,
	Fields: model.Fields{
		{Name: "tenant_id", Type: model.Text()},
		{Name: "item_id", Type: model.Text()},
		{Name: "location_id", Type: model.Text()},
	},
}

var ListMovementsArgsModel = model.Definition{
	Name: "list_movements_args",
	Wire: true,
	Fields: model.Fields{
		{Name: "tenant_id", Type: model.Text()},
		{Name: "item_id", Type: model.Text()},
		{Name: "batch_id", Type: model.Text()},
		{Name: "from", Type: model.NanoTime()},
		{Name: "to", Type: model.NanoTime()},
		{Name: "limit", Type: model.Int()},
	},
}

var ListExpiringArgsModel = model.Definition{
	Name: "list_expiring_args",
	Wire: true,
	Fields: model.Fields{
		{Name: "tenant_id", Type: model.Text()},
		{Name: "within_days", Type: model.Int()},
	},
}

var ListLowStockArgsModel = model.Definition{
	Name: "list_low_stock_args",
	Wire: true,
	Fields: model.Fields{
		{Name: "tenant_id", Type: model.Text()},
	},
}
