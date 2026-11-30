export type Slot = 'breakfast' | 'lunch' | 'dinner' | 'snack'

export type Confidence = 'ok' | 'guess' | 'unparsed'

export interface Ingredient {
  name: string
  quantity: number | null
  unit: string
  // Saved with the recipe (max 200 characters); an absent value is sent as empty.
  note?: string
  // Remembered product used for nutrition; null/absent when none.
  productId?: string | null
  // Output only (GET /recipes/{id}): the product the matcher used, remembered or by name.
  matchedProductId?: string | null
  // Import-only hints, used for highlighting and never sent to the API.
  raw?: string
  confidence?: Confidence
}

export interface DraftIngredient extends Ingredient {
  raw: string
  note: string
  confidence: Confidence
}

export interface RecipeDraft {
  title: string
  servings: number
  sourceUrl: string
  tags: string[]
  ingredients: DraftIngredient[]
  steps: string[]
  nutrition: Macros
  warnings: string[]
}

export interface Recipe {
  id: string
  title: string
  baseServings: number
  sourceUrl: string
  tags: string[]
  ingredients: Ingredient[]
  steps: string[]
  // Given (manual) per-portion values; null when unknown.
  nutrition?: Macros
  // Only in GET /recipes/{id}.
  nutritionPerPortion?: RecipeNutrition
}

export interface PlanEntry {
  id: string
  date: string
  slot: Slot
  recipeId: string | null
  freeText: string
  servings: number
  cookUserId: string | null
  done: boolean
  kind?: 'meal' | 'prep' | 'out'
  prepDishId?: string | null
  freezerItemId?: string | null
  outValues?: Macros | null
}

export interface ShoppingItem {
  id: string
  week: string
  name: string
  quantity: number | null
  unit: string
  checked: boolean
  manual: boolean
  haveQuantity?: number | null
  moved?: boolean
}

export interface Macros {
  kcal: number | null
  protein: number | null
  carbs: number | null
  fat: number | null
}

export interface Product {
  id: string
  name: string
  per100g: Macros
  pieceGrams: number | null
  densityGPerMl: number | null
  aliases: string[]
}

export interface NutritionSettings {
  enabled: boolean
  goal: Macros
  portionFactor: number | null
}

export type Source = 'recipe' | 'computed' | 'missing'

export interface MealNutrition {
  entryId: string
  title: string
  slot: Slot
  kind?: 'meal' | 'prep' | 'out'
  values: Macros
  sources: Record<keyof Macros, Source>
  approximate: boolean
  missing: boolean
}

export interface LogNutrition {
  id: string
  productId: string
  name: string
  quantity: number
  unit: 'g' | 'szt'
  values: Macros
  missing: boolean
}

export interface DaySummary {
  date: string
  total: Macros
  goal: Macros
  remaining: Macros
  meals: MealNutrition[]
  log: LogNutrition[]
  missingMeals: number
  missingLog: number
  incomplete: Record<keyof Macros, boolean>
  approximate: boolean
  /** Echo of the account's own portion scaling; null/undefined = off. */
  portionFactor?: number | null
}

export interface RecipeNutrition {
  values: Macros
  sources: Record<keyof Macros, Source>
  approximate: boolean
  unmatched: string[]
}

export interface PantryItem {
  id: string
  productId: string
  name: string
  quantity: number | null
  unit: string
  expiresOn: string // YYYY-MM-DD or empty
  staple: boolean
}

export interface PantryList {
  items: PantryItem[]
  reviewedAt: string | null
}

export interface PrepAllocation {
  entryId: string
  date: string
  slot: Slot
  servings: number
}

export interface PrepDish {
  id: string
  recipeId: string
  recipeTitle: string
  portions: number
  writtenOff: number
  allocated: number
  frozen: number
  remaining: number
  allocations: PrepAllocation[]
}

export interface PrepSession {
  id: string
  date: string
  name: string
  week: string
  cooked: boolean
  remaining: number
  dishes: PrepDish[]
}

export interface FreezerItem {
  id: string
  dishId: string | null
  recipeId: string | null
  title: string
  portions: number
  allocated: number
  remaining: number
  frozenOn: string
  allocations: PrepAllocation[]
}

export interface AssistantSettings {
  configured: boolean
  keyHint: string
  model: string
  defaultModel: string
}

export interface IngredientQuery {
  name: string
  quantity?: number | null
  unit?: string
}

export interface NewProductSuggestion {
  name: string
  per100g: Macros
  pieceGrams: number | null
  densityGPerMl: number | null
  aliases: string[]
}

export interface Suggestion {
  name: string
  kind: 'existing' | 'new' | 'none'
  productId?: string
  productName?: string
  newProduct?: NewProductSuggestion
  reason: string
}

export interface IngredientCandidate {
  name: string
  normalizedName: string
  currentProductId: string
  recipeIds: string[]
  recipeTitles: string[]
}

export interface DuplicateGroup {
  keepId: string
  absorbIds: string[]
  reason: string
}

export interface ProductUsage {
  recipes: number
  pantry: number
  foodLog: number
  shopping: number
}

export interface AssignResult {
  updated: number
  aliasAdded: boolean
  aliasConflict: string
}

export interface MergeResult {
  repointed: ProductUsage
  skippedAliases: string[]
}

export type DocumentCategory = 'identity' | 'property' | 'vehicle' | 'insurance' | 'warranty' | 'health' | 'contract' | 'other'

export interface Document {
  id: string
  title: string
  category: DocumentCategory
  issuer: string
  number: string
  issuedOn: string | null
  validFrom: string | null
  validUntil: string | null
  notes: string
  tags: string[]
  sensitive: boolean
  originalFilename: string
  contentType: string
  size: number
  sha256: string
  createdBy: string | null
  createdAt: string
  updatedAt: string
}

export type TaskPriority = 'low' | 'normal' | 'high'
export type TaskCategory = 'chores' | 'paperwork' | 'maintenance' | 'shopping' | 'other'
export type TaskStatus = 'open' | 'done' | 'cancelled'
export type TaskRecurrenceUnit = 'day' | 'week' | 'month'

export interface Task {
  id: string
  title: string
  description: string
  assigneeId: string | null
  dueDate: string | null
  priority: TaskPriority
  category: TaskCategory
  recurrenceInterval: number | null
  recurrenceUnit: TaskRecurrenceUnit | null
  status: TaskStatus
  doneAt: string | null
  doneBy: string | null
  createdAt: string
  updatedAt: string
  createdBy: string | null
}

export type PaymentDirection = 'out' | 'in'
export type PaymentCategory = 'housing' | 'utilities' | 'subscriptions' | 'transport' | 'health' | 'insurance' | 'other'
export type PaymentStatus = 'pending' | 'paid' | 'skipped'
export type PaymentRecurUnit = 'month' | 'year'

export interface Payment {
  id: string
  title: string
  direction: PaymentDirection
  amountCents: number
  category: PaymentCategory
  dueDate: string | null
  recurInterval: number | null
  recurUnit: PaymentRecurUnit | null
  status: PaymentStatus
  paidOn: string | null
  paidBy: string | null
  notes: string
  createdAt: string
  updatedAt: string
  createdBy: string | null
  next?: Payment | null
}

export type AssetCategory = 'electronics' | 'appliance' | 'furniture' | 'garden' | 'vehicle' | 'hobby' | 'other'
// Computed server-side, relative to today: the UI never re-counts the days itself.
export type WarrantyStatus = 'none' | 'active' | 'expiring' | 'expired'

export interface Asset {
  id: string
  name: string
  category: AssetCategory
  purchasedOn: string | null
  priceCents: number | null
  warrantyMonths: number | null
  warrantyUntil: string | null
  warrantyStatus: WarrantyStatus
  serialNumber: string | null
  location: string | null
  notes: string
  receiptDocumentId: string | null
  createdAt: string
  updatedAt: string
  createdBy: string | null
}

export interface PaymentSummary {
  inCents: number
  outCents: number
  byCategory: Record<string, number>
}
