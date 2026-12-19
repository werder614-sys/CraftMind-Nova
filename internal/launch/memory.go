package launch

import (
	"fmt"
	"runtime"
)

const MinMemoryMiB = 1024

type Memory struct{ Default, Max int }

func memoryBudget(available uint64) Memory {
	// Leave room for non-heap JVM memory, native libraries and the OS.
	maximum := 4096
	if available > 0 {
		maximum = max(0, int(available>>20)-512)
		maximum = min(65536, maximum/256*256)
	}
	if runtime.GOARCH == "386" {
		maximum = min(maximum, 1536)
	}
	return Memory{Default: min(4096, maximum), Max: maximum}
}

func Budget() Memory { return memoryBudget(availableBytes()) }
func (m Memory) Validate(mib int) error {
	if m.Max < MinMemoryMiB {
		return fmt.Errorf("Недостаточно свободной памяти для Java. Доступно %d МиБ, требуется не менее %d МиБ. Закройте другие приложения и повторите запуск.", m.Max, MinMemoryMiB)
	}
	if mib < MinMemoryMiB || mib > m.Max {
		return fmt.Errorf("available Java heap is %d–%d MiB", MinMemoryMiB, m.Max)
	}
	return nil
}
