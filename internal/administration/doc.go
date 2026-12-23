// Package administration holds ordinary admin/operator application
// operations used by the API and CLI (section 17.1): namespace
// lifecycle today. Handlers stay thin; state transitions live here
// behind the persistence bundle's single transaction site.
package administration
