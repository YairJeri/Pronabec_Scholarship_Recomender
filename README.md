# Sistema de Recomendación de Becas Pronabec Distribuido

Este proyecto implementa un sistema de recomendación distribuido utilizando el algoritmo de K-Vecinos más Cercanos (KNN). El sistema está desarrollado íntegramente en el lenguaje Go y utiliza una arquitectura de clúster Maestro-Trabajador para procesar grandes volúmenes de datos académicos.

## Características principales

- Algoritmos propios: Implementación desde cero de normalización de datos (StandardScaler), codificación (OneHotEncoder) y reducción de dimensionalidad mediante PCA (Algoritmo de Jacobi).
- Recomendación por simulación: El sistema evalúa la probabilidad de éxito de un estudiante simulando postulaciones a diferentes tipos de becas.
- Arquitectura distribuida: Uso de gRPC para la comunicación entre el nodo maestro y los nodos trabajadores.
- Pruebas de rendimiento: Incluye herramientas para comparar el tiempo de ejecución entre modo secuencial, paralelo local y distribuido.

## Requisitos previos

Para compilar y ejecutar el proyecto es necesario tener instalado:
- Go (versión 1.21 o superior)
- Git

## Instalación y configuración

1. Clonar el repositorio:
   ```bash
   git clone https://github.com/YairJeri/Pronabec_Scholarship_Recomender.git
   cd ProjectPRONABEC
   ```

2. Descargar las dependencias necesarias:
   ```bash
   go mod tidy
   ```

## Compilación

Se han incluido scripts para facilitar la compilación en diferentes sistemas operativos:

```bash
# Para Linux o macOS:
./build.sh

# Para Windows:
build.bat
```

## Guía de uso

### 1. Nodo Maestro
El maestro se encarga de la interfaz web y de coordinar a los trabajadores. Para iniciarlo:
```bash
./bin/master
```
Por defecto, el maestro buscará el dataset en `data/pronabec_dataset_1M.csv` y escuchará en el puerto 8080.

### 2. Nodos Trabajadores
Se pueden iniciar múltiples trabajadores en la misma máquina o en máquinas diferentes:
```bash
./bin/worker -port 50051
./bin/worker -port 50052
```

### 3. Ejecución en red (Múltiples PCs)
Si se desea ejecutar en diferentes computadoras dentro de la misma red:
- En la máquina del Maestro, identificar la IP local (ej. 192.168.1.50).
- En las máquinas de los Trabajadores, iniciar indicando la IP del maestro:
  ```bash
  ./bin/worker --master="192.168.1.50:9000" --master-http="192.168.1.50:8080" --port=50051
  ```

### 4. Interfaz de Usuario
Una vez iniciado el sistema, se puede acceder al panel de control desde el navegador en: `http://localhost:8080`. Desde ahí se pueden ejecutar los benchmarks y solicitar recomendaciones.
