package domain

import "testing"

func TestFindItinerariesFiltersOnlyByDateIgnoringTime(t *testing.T) {
	// Trecho 1 às 14:00 e Trecho 2 às 08:00 na MESMA data:
	// Como o horário não é mais critério de filtragem, a conexão deve ser retornada.
	ride1, err := NewRide("SERVER_A_RIDE_0001", "SERVER_A", "driverA", []string{"Salvador", "Feira"}, "2026-12-10", "14:00", 3, []float64{30.0})
	if err != nil {
		t.Fatalf("NewRide ride1: %v", err)
	}
	ride2, err := NewRide("SERVER_B_RIDE_0001", "SERVER_B", "driverB", []string{"Feira", "Conquista"}, "2026-12-10", "08:00", 2, []float64{45.0})
	if err != nil {
		t.Fatalf("NewRide ride2: %v", err)
	}
	// Carona em outra data não deve entrar no resultado.
	rideOtherDate, err := NewRide("SERVER_C_RIDE_0001", "SERVER_C", "driverC", []string{"Salvador", "Conquista"}, "2026-12-11", "09:00", 3, []float64{60.0})
	if err != nil {
		t.Fatalf("NewRide rideOtherDate: %v", err)
	}

	results := FindItineraries([]*Ride{ride1, ride2, rideOtherDate}, SearchFilter{
		Origin:      "Salvador",
		Destination: "Conquista",
		Date:        "2026-12-10",
	})

	if len(results) != 1 {
		t.Fatalf("esperava 1 itinerário combinado na data 2026-12-10 (independente da hora), obteve %d", len(results))
	}
	if len(results[0].Segments) != 2 {
		t.Fatalf("esperava 2 trechos no itinerário, obteve %d", len(results[0].Segments))
	}
	if results[0].Segments[0].RideID != "SERVER_A_RIDE_0001" || results[0].Segments[1].RideID != "SERVER_B_RIDE_0001" {
		t.Fatalf("trechos inesperados: %+v", results[0].Segments)
	}
	if results[0].TotalPrice != 75.0 {
		t.Fatalf("esperava preço total 75.0, obteve %.2f", results[0].TotalPrice)
	}
	if results[0].AvailableSeats != 2 {
		t.Fatalf("esperava 2 vagas disponíveis (gargalo), obteve %d", results[0].AvailableSeats)
	}
}
