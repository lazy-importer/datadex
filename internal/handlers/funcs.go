package handlers

import (
	"html/template"
	"strings"
)

// TemplateFuncs fournit les helpers simples pour les templates :
// - dict : regroupe plusieurs variables dans une tranche pour les composants partagés
// - add / sub : calculs arithmétiques pour la pagination
// - imgbig : passe une capsule Steam 231x87 en 616x353 pour les grands visuels
func TemplateFuncs() template.FuncMap {
	return template.FuncMap{
		"dict":   func(game any, d any, q any) []any { return []any{game, d, q} },
		"add":    func(a, b int) int { return a + b },
		"sub":    func(a, b int) int { return a - b },
		"imgbig": func(u string) string { return strings.ReplaceAll(u, "capsule_231x87.jpg", "capsule_616x353.jpg") },
	}
}
